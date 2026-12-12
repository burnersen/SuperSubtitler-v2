// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"log/slog"
)

func serve(ctx context.Context, cfg config, paths appPaths, out *output, logger *slog.Logger, open bool) error {
	return userError(nil, "The web page is not built yet", "Give files on the command line.")
}
