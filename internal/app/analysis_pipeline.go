package app

import (
	"context"
	"errors"
	"io"

	"faultline/internal/engine"
	"faultline/internal/model"
)

func analyzeLog(ctx context.Context, r io.Reader, source string, opts AnalyzeOptions, surface string, persist bool) (*model.Analysis, error) {
	return analyzeLogWithEngine(ctx, engine.NewWithContext(ctx, logEngineOptions(opts)), r, source, opts, surface, persist)
}

func analyzeLogWithEngine(ctx context.Context, eng *engine.Engine, r io.Reader, source string, opts AnalyzeOptions, surface string, persist bool) (*model.Analysis, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data, err := engine.ReadLogInput(r)
	if err != nil {
		return nil, err
	}
	a, err := eng.AnalyzeBytes(data)
	if contextErr := ctx.Err(); contextErr != nil {
		return nil, contextErr
	}
	if a != nil {
		a.Source = source
	}
	if a != nil || errors.Is(err, engine.ErrNoMatch) {
		var prepErr error
		a, prepErr = prepareAnalysisWithStore(ctx, a, string(data), "log", surface, opts, persist)
		if prepErr != nil {
			return nil, prepErr
		}
	}
	return a, err
}

func logEngineOptions(opts AnalyzeOptions) engine.Options {
	return engine.Options{
		PlaybookDir:       opts.PlaybookDir,
		PlaybookPackDirs:  opts.PlaybookPackDirs,
		GitContextEnabled: opts.GitContextEnabled,
		GitSince:          opts.GitSince,
		RepoPath:          opts.RepoPath,
		BayesEnabled:      opts.BayesEnabled,
	}
}
