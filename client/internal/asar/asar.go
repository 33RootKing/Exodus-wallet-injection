package asar

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type Header struct {
	Files map[string]HeaderEntry `json:"files"`
}

type HeaderEntry struct {
	Size   int64  `json:"size"`
	Offset string `json:"offset"`
}

type PackageInfo struct {
	Name        string `json:"name"`
	ProductName string `json:"productName"`
	Version     string `json:"version"`
}

type Source struct {
	Label string
	Data  []byte
	Hash  string
	Size  int64
	Info  PackageInfo
}

func ReadPackage(path string) (PackageInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return PackageInfo{}, err
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return PackageInfo{}, err
	}
	return readPackageFrom(f, st.Size())
}

func ReadPackageBytes(data []byte) (PackageInfo, error) {
	return readPackageFrom(bytes.NewReader(data), int64(len(data)))
}

func readPackageFrom(r io.ReaderAt, fileSize int64) (PackageInfo, error) {
	var pkg PackageInfo
	if fileSize < 16 {
		return pkg, errors.New("not an asar archive (too small)")
	}
	head := make([]byte, 8)
	if _, err := r.ReadAt(head, 0); err != nil {
		return pkg, err
	}
	if binary.LittleEndian.Uint32(head[0:4]) != 4 {
		return pkg, errors.New("not an asar archive (bad header)")
	}
	headerSize := int64(binary.LittleEndian.Uint32(head[4:8]))
	if headerSize < 8 || headerSize > 256<<20 || 8+headerSize > fileSize {
		return pkg, errors.New("invalid asar header size")
	}
	headerBuf := make([]byte, headerSize)
	if _, err := r.ReadAt(headerBuf, 8); err != nil {
		return pkg, err
	}
	jsonLen := int64(binary.LittleEndian.Uint32(headerBuf[4:8]))
	if jsonLen < 2 || 8+jsonLen > headerSize {
		return pkg, errors.New("invalid asar header json length")
	}
	var hdr Header
	if err := json.Unmarshal(headerBuf[8:8+jsonLen], &hdr); err != nil {
		return pkg, fmt.Errorf("parse asar header: %w", err)
	}
	ent, ok := hdr.Files["package.json"]
	if !ok {
		return pkg, errors.New("asar has no package.json")
	}
	off, err := strconv.ParseInt(strings.TrimSpace(ent.Offset), 10, 64)
	if err != nil || off < 0 || ent.Size <= 0 || ent.Size > 8<<20 {
		return pkg, errors.New("invalid package.json entry in asar")
	}
	dataOffset := int64(8) + headerSize + off
	if dataOffset+ent.Size > fileSize {
		return pkg, errors.New("package.json entry out of range")
	}
	buf := make([]byte, ent.Size)
	if _, err := r.ReadAt(buf, dataOffset); err != nil {
		return pkg, err
	}
	if err := json.Unmarshal(buf, &pkg); err != nil {
		return pkg, fmt.Errorf("parse package.json: %w", err)
	}
	return pkg, nil
}

func IsExodusPackage(info PackageInfo) bool {
	return strings.EqualFold(strings.TrimSpace(info.Name), "exodus") ||
		strings.EqualFold(strings.TrimSpace(info.ProductName), "Exodus")
}

func SHA256File(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", n, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func LoadSourceFromBytes(data []byte, label, kind string) (*Source, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%s asar is empty", kind)
	}
	info, err := ReadPackageBytes(data)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s asar from %s: %w", kind, label, err)
	}
	if !IsExodusPackage(info) {
		return nil, fmt.Errorf("%s asar from %s is not an Exodus app.asar (package.json name/productName is not Exodus)", kind, label)
	}
	sum := sha256.Sum256(data)
	return &Source{
		Label: label,
		Data:  data,
		Hash:  hex.EncodeToString(sum[:]),
		Size:  int64(len(data)),
		Info:  info,
	}, nil
}

func FetchRemotePatchedSource(rawURL string) (*Source, error) {
	client := &http.Client{Timeout: 5 * time.Minute}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create remote request: %w", err)
	}
	req.Header.Set("User-Agent", "google chrom / 420 69")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch remote patched asar: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch remote patched asar: HTTP %s", resp.Status)
	}
	const maxRemoteAsarSize = 512 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxRemoteAsarSize+1))
	if err != nil {
		return nil, fmt.Errorf("read remote patched asar: %w", err)
	}
	if len(data) > maxRemoteAsarSize {
		return nil, errors.New("remote patched asar is too large")
	}
	return LoadSourceFromBytes(data, "remote ("+rawURL+")", "patched")
}
