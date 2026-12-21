package source

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"time"
)

const (
	maxTries     = 6
	stallTimeout = time.Minute
)

// retryPause grows with each failed try. Tests make it shorter.
var retryPause = 5 * time.Second

// Download fetches a file. After an interruption it continues where it stopped.
func Download(ctx context.Context, s Source, f File, target string, progress func(float64)) error {
	out, err := os.Create(target)
	if err != nil {
		return err
	}
	defer out.Close()
	var done int64
	for try := 1; done < f.Size; {
		n, err := appendFrom(ctx, s, f, done, out, progress)
		done += n
		var final Error
		var disk *fs.PathError
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case errors.As(err, &final), errors.As(err, &disk) && disk.Path == target:
			return err
		case n > 0:
			try = 1
			continue
		}
		if try++; try > maxTries {
			return Error("The download broke off several times")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(retryPause * time.Duration(try-1)):
		}
	}
	return out.Close()
}

// appendFrom copies from offset on until the source has nothing more or breaks off.
func appendFrom(ctx context.Context, s Source, f File, offset int64, out *os.File, progress func(float64)) (copied int64, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	in, err := s.Open(ctx, f, offset)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	stalled := time.AfterFunc(stallTimeout, func() { cancel(); in.Close() })
	defer stalled.Stop()
	buffer := make([]byte, 1<<20)
	for {
		n, err := in.Read(buffer)
		if n > 0 {
			stalled.Reset(stallTimeout)
			if offset+copied+int64(n) > f.Size {
				return copied, Error("The file was changed during the download")
			}
			if _, err := out.Write(buffer[:n]); err != nil {
				return copied, err
			}
			copied += int64(n)
			progress(float64(offset+copied) / float64(f.Size))
		}
		if err == io.EOF {
			return copied, nil
		}
		if err != nil {
			return copied, err
		}
	}
}
