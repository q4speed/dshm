package service

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"embed"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/tools/domain"
)

//go:embed builtin/weekly/*
var builtin embed.FS

// Assemble the optional, dependency-free npm bundle from the release sources.
// Stable headers keep the artifact identical on every installation of this build.
func weeklyBundle() (domain.Item, []byte, error) {
	var b bytes.Buffer
	var empty domain.Item
	gz := gzip.NewWriter(&b)
	tarball := tar.NewWriter(gz)
	for _, name := range []string{"package.json", "cordis.patch.yml", "index.js"} {
		raw, err := builtin.ReadFile("builtin/weekly/" + name)
		if err != nil {
			return empty, nil, err
		}
		if err = tarball.WriteHeader(&tar.Header{Name: "package/" + name, Mode: 0644, Size: int64(len(raw)), Typeflag: tar.TypeReg, Format: tar.FormatUSTAR}); err != nil {
			return empty, nil, err
		}
		if _, err = tarball.Write(raw); err != nil {
			return empty, nil, err
		}
	}
	if err := tarball.Close(); err != nil {
		return empty, nil, err
	}
	if err := gz.Close(); err != nil {
		return empty, nil, err
	}
	x, err := domain.Plugin(b.Bytes())
	x.Origin = "builtin"
	x.Name = "周报助手"
	return x, b.Bytes(), err
}
