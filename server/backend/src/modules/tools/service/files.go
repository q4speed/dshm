package service

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"github.com/q4speed/1panel-dsh/server/backend/src/modules/tools/domain"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func digest(data []byte) string           { h := sha256.Sum256(data); return hex.EncodeToString(h[:]) }
func (s Service) folder(id string) string { return filepath.Join(s.Dir, "extensions", id) }
func (s Service) put(id, role, path string, b []byte) (domain.Artifact, error) {
	f := domain.Artifact{FileKey: domain.ID(), Path: path, Size: len(b), SHA256: digest(b), Role: role}
	if err := os.MkdirAll(s.folder(id), 0700); err != nil {
		return f, err
	}
	file, err := os.OpenFile(filepath.Join(s.folder(id), f.FileKey), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return f, err
	}
	_, err = file.Write(b)
	if err == nil {
		err = file.Sync()
	}
	if e := file.Close(); err == nil {
		err = e
	}
	if err != nil {
		s.discard(id, f)
	}
	return f, err
}
func (s Service) read(id string, f domain.Artifact) ([]byte, error) {
	if !domain.ValidID(id) || !domain.ValidID(f.FileKey) {
		return nil, domain.Package
	}
	b, err := os.ReadFile(filepath.Join(s.folder(id), f.FileKey))
	if err != nil || f.Size != len(b) || f.SHA256 != digest(b) {
		return nil, domain.Failure("asset_unavailable")
	}
	return b, nil
}
func (s Service) remove(id string) error {
	if !domain.ValidID(id) {
		return domain.Invalid
	}
	return os.RemoveAll(s.folder(id))
}
func (s Service) discard(id string, f domain.Artifact) {
	if domain.ValidID(id) && domain.ValidID(f.FileKey) {
		_ = os.Remove(filepath.Join(s.folder(id), f.FileKey))
	}
}

const pngPrefix = "data:image/png;base64,"

func encodeIcon(b []byte) string { return pngPrefix + base64.StdEncoding.EncodeToString(b) }
func iconData(i *domain.Icon) ([]byte, error) {
	if i == nil {
		return nil, nil
	}
	if i.File != nil {
		return nil, domain.Invalid
	}
	if i.Type == "preset" && i.Src == "" && slices.Contains(strings.Fields("network globe cloud server database webhook cable cpu terminal code braces git wrench bot sparkles search folder files document spreadsheet notes book library layers mail calendar messages users briefcase chart shield lock"), i.Name) && slices.Contains(strings.Fields("blue sky teal green orange rose violet slate"), i.Color) {
		return nil, nil
	}
	src, ok := strings.CutPrefix(i.Src, pngPrefix)
	if !ok || i.Type != "upload" || i.Name != "" || i.Color != "" || len(src) > 512<<10 {
		return nil, domain.Invalid
	}
	b, err := base64.StdEncoding.DecodeString(src)
	if err != nil {
		return nil, domain.Invalid
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width != cfg.Height || cfg.Width > 512 {
		return nil, domain.Invalid
	}
	if _, err = png.Decode(bytes.NewReader(b)); err != nil {
		return nil, domain.Invalid
	}
	return b, nil
}
