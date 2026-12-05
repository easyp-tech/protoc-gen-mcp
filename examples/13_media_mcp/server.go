package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"strings"

	archivev1 "github.com/easyp-tech/protoc-gen-mcp/examples/13_media_mcp/proto"
	"github.com/easyp-tech/protoc-gen-mcp/mcpruntime"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/proto"
)

type archiveService struct {
	entries []*archivev1.CatalogEntry
	// emptyMIMEForRecord lets tests exercise empty dynamic MIME error handling.
	emptyMIMEForRecord string
	// emptyBytesForRecord lets tests exercise empty bytes omission.
	emptyBytesForRecord string
}

func defaultArchiveService() *archiveService {
	return &archiveService{
		entries: []*archivev1.CatalogEntry{
			{
				RecordId:  "spb-gazette-1895",
				Title:     "Saint Petersburg Gazette (1895)",
				Year:      1895,
				PageCount: 12,
			},
			{
				RecordId:  "moscow-chronicle-1902",
				Title:     "Moscow Historical Chronicle (1902)",
				Year:      1902,
				PageCount: 24,
			},
		},
	}
}

func (a *archiveService) SearchCatalog(_ context.Context, req *archivev1.SearchCatalogRequest) (*archivev1.SearchCatalogResponse, error) {
	query := strings.ToLower(strings.TrimSpace(req.GetQuery()))
	limit := int(req.GetLimit())
	if limit <= 0 {
		limit = 10
	}

	var matched []*archivev1.CatalogEntry
	for _, entry := range a.entries {
		haystack := strings.ToLower(fmt.Sprintf("%s %s %d", entry.GetRecordId(), entry.GetTitle(), entry.GetYear()))
		if strings.Contains(haystack, query) {
			matched = append(matched, entry)
			if len(matched) >= limit {
				break
			}
		}
	}
	return &archivev1.SearchCatalogResponse{Entries: matched}, nil
}

func (a *archiveService) GetPageImage(_ context.Context, req *archivev1.GetPageImageRequest) (*archivev1.GetPageImageResponse, error) {
	var found *archivev1.CatalogEntry
	for _, entry := range a.entries {
		if entry.GetRecordId() == req.GetRecordId() {
			found = entry
			break
		}
	}
	if found == nil {
		return nil, fmt.Errorf("record %q not found", req.GetRecordId())
	}
	if req.GetPage() < 1 || req.GetPage() > found.GetPageCount() {
		return nil, fmt.Errorf("page %d out of range 1..%d for record %q", req.GetPage(), found.GetPageCount(), found.GetRecordId())
	}

	const width, height = 16, 12
	var pngBytes []byte
	if a.emptyBytesForRecord != req.GetRecordId() {
		var err error
		pngBytes, err = renderSamplePagePNG(width, height, req.GetPage())
		if err != nil {
			return nil, fmt.Errorf("render scan: %w", err)
		}
	}

	mimeType := "image/png"
	if a.emptyMIMEForRecord == req.GetRecordId() {
		mimeType = ""
	}

	return &archivev1.GetPageImageResponse{
		RecordId: found.GetRecordId(),
		Page:     req.GetPage(),
		Image:    pngBytes,
		MimeType: mimeType,
		Width:    width,
		Height:   height,
		Url:      proto.String(fmt.Sprintf("https://archive.example.org/items/%s/page/%d", found.GetRecordId(), req.GetPage())),
	}, nil
}

func renderSamplePagePNG(width, height int, page int32) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	paper := color.RGBA{R: 245, G: 238, B: 220, A: 255}
	ink := color.RGBA{R: 48, G: 36, B: 28, A: 255}
	accent := color.RGBA{R: uint8((page * 37) % 200), G: 64, B: 48, A: 255}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			c := paper
			if x == 0 || y == 0 || x == width-1 || y == height-1 {
				c = ink
			} else if y%3 == 0 && x >= 2 && x <= width-3 {
				c = accent
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func newMediaServer(ctx context.Context, svc *archiveService, logger *slog.Logger, extraOpts ...mcpruntime.ServerOption) (*mcp.Server, error) {
	opts := make([]mcpruntime.ServerOption, 0, 1+len(extraOpts))
	if logger != nil {
		opts = append(opts, mcpruntime.WithLogger(logger))
	}
	opts = append(opts, extraOpts...)
	return archivev1.NewMediaMCPServer(ctx, archivev1.MediaMCPHandlers{
		ArchiveAPI: svc,
	}, opts...)
}
