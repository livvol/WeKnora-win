package im

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tencent/WeKnora/internal/infrastructure/docparser"
	"github.com/Tencent/WeKnora/internal/infrastructure/docparser/anydoc"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// readIMAttachmentDocument parses a non-image IM attachment with the same
// engine routing the knowledge pipeline uses. The desktop Lite build ships no
// docreader service, so docx/xlsx/pptx go through the in-process anydoc engine;
// when the selected reader fails (for example a PDF on desktop, where the lazy
// gRPC client still reports connected), it falls back to anydoc for any format
// anydoc can convert, or to a connected docreader when anydoc was the first
// choice so server builds keep the parser they had before anydoc was preferred.
func (s *Service) readIMAttachmentDocument(
	ctx context.Context, req *types.ReadRequest,
) (*types.ReadResult, error) {
	fileType := req.FileType
	engine := types.DefaultParserEngine(fileType)
	parseReq := *req
	parseReq.ParserEngine = engine

	reader, err := docparser.NewReader(ctx, engine, fileType, false, docparser.ReaderDeps{
		Remote: s.documentReader,
	})
	if err == nil {
		var result *types.ReadResult
		if result, err = readIMAttachmentWith(ctx, reader, &parseReq, "document parser"); err == nil {
			return result, nil
		}
	}

	if engine == docparser.AnydocEngineName && s.documentReader != nil && s.documentReader.IsConnected() {
		fallbackReq := parseReq
		fallbackReq.ParserEngine = docparser.BuiltinEngineName
		result, fallbackErr := readIMAttachmentWith(ctx, s.documentReader, &fallbackReq, "docreader fallback")
		if fallbackErr == nil {
			return result, nil
		}
		return nil, errors.Join(err, fallbackErr)
	}

	if engine != docparser.AnydocEngineName && anydoc.Available() && anydoc.Supports(fileType, "") {
		fallback, fallbackNewErr := docparser.NewReader(ctx, docparser.AnydocEngineName, fileType, false, docparser.ReaderDeps{
			Remote: s.documentReader,
		})
		if fallbackNewErr != nil {
			return nil, errors.Join(err, fallbackNewErr)
		}
		result, fallbackErr := readIMAttachmentWith(ctx, fallback, &parseReq, "anydoc fallback")
		if fallbackErr == nil {
			return result, nil
		}
		return nil, errors.Join(err, fallbackErr)
	}

	return nil, err
}

// readIMAttachmentWith runs one reader and reports soft parser failures (nil
// result or result.Error) as errors so the caller can fall back.
func readIMAttachmentWith(
	ctx context.Context, reader interfaces.DocReader, req *types.ReadRequest, label string,
) (*types.ReadResult, error) {
	result, err := reader.Read(ctx, req)
	switch {
	case err != nil:
		return nil, err
	case result == nil:
		return nil, fmt.Errorf("%s returned no result", label)
	case result.Error != "":
		return nil, fmt.Errorf("%s error: %s", label, result.Error)
	}
	return result, nil
}
