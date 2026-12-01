package imageconv

import (
	"context"
	"errors"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

var ErrUnavailable = errors.New("no heic converter available")

const convertTimeout = 45 * time.Second

type spec struct {
	name  string
	build func(src, dst string) []string
}

type Converter struct {
	once     sync.Once
	selected *spec
	run      func(src, dst string) error
}

func New() *Converter {
	return &Converter{}
}

func candidates() []spec {
	list := []spec{
		{
			name: "heif-convert",
			build: func(src, dst string) []string {
				return []string{"-q", "92", src, dst}
			},
		},
		{
			name: "magick",
			build: func(src, dst string) []string {
				return []string{src + "[0]", "-quality", "92", "-auto-orient", dst}
			},
		},
		{
			name: "ffmpeg",
			build: func(src, dst string) []string {
				return []string{"-hide_banner", "-loglevel", "error", "-y", "-i", src, "-frames:v", "1", "-q:v", "2", dst}
			},
		},
	}

	if runtime.GOOS != "windows" {
		list = append(list, spec{
			name: "convert",
			build: func(src, dst string) []string {
				return []string{src + "[0]", "-quality", "92", "-auto-orient", dst}
			},
		})
	}

	if runtime.GOOS == "darwin" {
		list = append(list, spec{
			name: "sips",
			build: func(src, dst string) []string {
				return []string{"-s", "format", "jpeg", src, "--out", dst}
			},
		})
	}

	return list
}

func (c *Converter) resolve() *spec {
	c.once.Do(func() {
		for i := range candidates() {
			if _, err := exec.LookPath(candidates()[i].name); err == nil {
				picked := candidates()[i]
				c.selected = &picked
				return
			}
		}
	})
	return c.selected
}

func (c *Converter) Available() bool {
	return nativeAvailable() || c.resolve() != nil
}

func (c *Converter) Name() string {
	if trimmer := c.resolve(); trimmer != nil {
		return trimmer.name
	}
	if nativeAvailable() {
		// The Windows imaging stack decodes HEIF when the free HEIF Image
		// Extension is installed; there is nothing to install or point at.
		return "windows-imaging"
	}
	return ""
}

func (c *Converter) ConvertHEIC(src, dst string) error {
	// An injected run replaces the external tool entirely, so it must not be
	// gated on a converter being installed (the tests and the tray use it).
	var selected *spec
	if c.run == nil {
		// The operating system's own decoder comes first: on Windows it needs no
		// extra download and it is what makes an iPhone photo show a thumbnail
		// on a machine where heif-convert, magick and ffmpeg were never
		// installed. A machine without the HEIF codec answers ErrUnavailable and
		// falls through to the command-line tools below, unchanged.
		if nativeAvailable() {
			if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
				return err
			}
			if err := convertNative(src, dst); err == nil {
				if err := validate(dst); err == nil {
					return c.normalize(src, dst)
				}
				os.Remove(dst)
			} else if !errors.Is(err, ErrUnavailable) {
				os.Remove(dst)
			}
		}
		selected = c.resolve()
		if selected == nil {
			return ErrUnavailable
		}
	}

	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), convertTimeout)
	defer cancel()

	if c.run != nil {
		if err := c.run(src, dst); err != nil {
			os.Remove(dst)
			return err
		}
	} else {
		cmd := exec.CommandContext(ctx, selected.name, selected.build(src, dst)...)
		var stderr strings.Builder
		cmd.Stderr = &stderr

		if err := cmd.Run(); err != nil {
			os.Remove(dst)
			message := strings.TrimSpace(stderr.String())
			if message == "" {
				return err
			}
			return errors.New(selected.name + ": " + message)
		}
	}

	if err := validate(dst); err != nil {
		return err
	}

	return c.normalize(src, dst)
}

func validate(path string) error {
	handle, err := os.Open(path)
	if err != nil {
		return err
	}
	defer handle.Close()

	info, err := handle.Stat()
	if err != nil {
		return err
	}
	if info.Size() < 128 {
		os.Remove(path)
		return errors.New("converted file is too small")
	}

	config, err := jpeg.DecodeConfig(handle)
	if err != nil {
		os.Remove(path)
		return errors.New("converted file is not a valid jpeg")
	}
	if config.Width < 8 || config.Height < 8 {
		os.Remove(path)
		return errors.New("converted file has no usable dimensions")
	}

	return nil
}

func IsHEIC(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".heic" || ext == ".heif"
}
