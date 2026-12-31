package engine

import (
	"archive/zip"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

var httpClient = &http.Client{Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	ResponseHeaderTimeout: 60 * time.Second,
	TLSHandshakeTimeout:   30 * time.Second,
	IdleConnTimeout:       30 * time.Second,
}}

type sums struct{ md5, sha256 string }

// download fetches a file into dir. It continues a partial file, waits while
// the run is paused, and tries again when the connection drops.
func download(j *Job, dir, link string, want sums) (string, error) {
	u, err := url.Parse(link)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	file := filepath.Join(dir, path.Base(u.Path))
	if want != (sums{}) && verify(file, want) == nil {
		j.Logf("Already downloaded: %s", filepath.Base(file))
		return file, nil
	}
	j.Logf("Downloading %s", link)
	part, tag := file+".part", ""
	os.Remove(part) // a leftover from another day may be another version
	fails := 0
	for {
		if err := j.gate(); err != nil {
			return "", err
		}
		before := size(part)
		done, newTag, err := fetch(j, link, part, tag)
		tag = newTag
		if done {
			break
		}
		if errors.Is(err, errPaused) {
			continue
		}
		if errors.Is(err, ErrCanceled) {
			return "", err
		}
		var fatal *stop
		if errors.As(err, &fatal) {
			return "", err
		}
		if size(part) > before {
			fails = 0
		}
		if fails++; fails > 5 {
			return "", fmt.Errorf("download failed: %w", err)
		}
		j.Warnf("Connection problem, trying again: %v", err)
		if err := j.sleep(time.Duration(fails*fails) * time.Second); err != nil {
			return "", err
		}
	}
	if err := verify(part, want); err != nil {
		os.Remove(part)
		return "", err
	}
	os.Remove(file)
	return file, os.Rename(part, file)
}

var errPaused = errors.New("paused")

func size(p string) int64 {
	if fi, err := os.Stat(p); err == nil {
		return fi.Size()
	}
	return 0
}

func fetch(j *Job, link, part, tag string) (done bool, newTag string, err error) {
	have := size(part)
	if tag == "" {
		have = 0 // without a tag the server cannot promise the same file
	}
	req, err := http.NewRequest("GET", link, nil)
	if err != nil {
		return false, tag, err
	}
	req.Header.Set("User-Agent", "dots-rtx")
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
		req.Header.Set("If-Range", tag)
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return false, tag, err
	}
	defer res.Body.Close()
	mode := os.O_CREATE | os.O_WRONLY
	switch {
	case res.StatusCode == http.StatusPartialContent && have > 0:
		mode |= os.O_APPEND
	case res.StatusCode == http.StatusOK:
		mode |= os.O_TRUNC
		have = 0
	case res.StatusCode >= 500 || res.StatusCode == 429:
		return false, tag, fmt.Errorf("the server answered %s", res.Status)
	default:
		return false, tag, stopf(Failed, "The download address answered %s", res.Status)
	}
	if t := res.Header.Get("Content-Type"); strings.HasPrefix(t, "text/html") {
		return false, tag, stopf(NeedsYou, "The site wants you to sign in or confirm first. Open the page to download it")
	}
	if tag = res.Header.Get("ETag"); strings.HasPrefix(tag, "W/") {
		tag = ""
	}
	if tag == "" {
		tag = res.Header.Get("Last-Modified")
	}
	total := int64(-1)
	if res.ContentLength >= 0 {
		total = have + res.ContentLength
	}
	f, err := os.OpenFile(part, mode, 0o644)
	if err != nil {
		return false, tag, err
	}
	defer f.Close()
	// A stalled connection must not hang the run.
	stall := time.AfterFunc(60*time.Second, func() { res.Body.Close() })
	defer stall.Stop()
	buf := make([]byte, 256<<10)
	for {
		if s := j.get(); s.cancel {
			return false, tag, ErrCanceled
		} else if s.paused {
			return false, tag, errPaused
		}
		n, rerr := res.Body.Read(buf)
		if n > 0 {
			stall.Reset(60 * time.Second)
			if _, err := f.Write(buf[:n]); err != nil {
				return false, tag, stopf(Failed, "Could not write the download: %v", err)
			}
			have += int64(n)
			j.Bytes(have, total)
		}
		if rerr == io.EOF {
			if total >= 0 && have != total {
				return false, tag, io.ErrUnexpectedEOF
			}
			return true, tag, nil
		}
		if rerr != nil {
			return false, tag, rerr
		}
	}
}

func verify(file string, want sums) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	check := func(h hash.Hash, want string) error {
		if want == "" {
			return nil
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return err
		}
		if _, err := io.Copy(h, f); err != nil {
			return err
		}
		if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, want) {
			return stopf(Failed, "The download does not match its published checksum, so it was not run")
		}
		return nil
	}
	if err := check(md5.New(), want.md5); err != nil {
		return err
	}
	return check(sha256.New(), want.sha256)
}

// unzip extracts an archive and refuses entries that point outside dest.
func unzip(j *Job, file, dest string) error {
	z, err := zip.OpenReader(file)
	if err != nil {
		return stopf(NeedsYou, "The download is not a ZIP file. The site may want you to sign in first")
	}
	defer z.Close()
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	for i, e := range z.File {
		if j.get().force {
			return ErrCanceled
		}
		j.Report(Installing, float64(i)/float64(len(z.File)))
		name := filepath.FromSlash(strings.ReplaceAll(e.Name, `\`, "/"))
		if !filepath.IsLocal(name) {
			return fmt.Errorf("the archive holds an unsafe path: %s", e.Name)
		}
		p := filepath.Join(dest, name)
		if e.FileInfo().IsDir() {
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := extract(e, p); err != nil {
			return err
		}
	}
	return nil
}

func extract(e *zip.File, p string) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	r, err := e.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.Create(p)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, r); err != nil {
		w.Close()
		return err
	}
	return w.Close()
}
