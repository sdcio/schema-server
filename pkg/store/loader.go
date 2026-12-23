// Copyright 2026 Nokia
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package store

import (
	"context"
	"fmt"
	"time"

	"github.com/sdcio/logger"

	"github.com/sdcio/schema-server/pkg/config"
)

// Loader compiles and saves schemas, and limits how many are in memory for that
// at the same time. Each store has one, and every load has to go through it.
type Loader struct {
	compile CompileFunc
	// slots has one element for each load that is running
	slots chan struct{}
}

// Option changes how a store loads schemas.
type Option func(*Loader)

// WithMaxParallelLoads sets how many schemas are loaded at the same time.
// Less than one means the default.
func WithMaxParallelLoads(n int) Option {
	return func(l *Loader) {
		if n < 1 {
			n = config.DefaultMaxParallelLoads
		}
		l.slots = make(chan struct{}, n)
	}
}

// WithCompiler replaces Compile, so that tests can block a load or let it fail.
// There is no second compiler to choose.
func WithCompiler(compile CompileFunc) Option {
	return func(l *Loader) { l.compile = compile }
}

func NewLoader(opts ...Option) *Loader {
	l := &Loader{
		compile: Compile,
		slots:   make(chan struct{}, config.DefaultMaxParallelLoads),
	}
	for _, opt := range opts {
		opt(l)
	}
	return l
}

// Load compiles cfg and passes the result to save. If too many schemas are
// loading, it first waits for one to finish or for the end of ctx.
//
// The limit includes save, because the compiled schema is in memory until then.
// save must not call Load: it would wait for its own slot.
func (l *Loader) Load(ctx context.Context, cfg *config.SchemaConfig, save func(CompiledSchema) error) error {
	if err := l.acquire(ctx, cfg); err != nil {
		return err
	}
	defer func() { <-l.slots }()

	sc, err := l.compile(ctx, cfg)
	if err != nil {
		return err
	}
	now := time.Now()
	if err := save(sc); err != nil {
		return err
	}
	logger.FromContext(ctx).Info("schema saved", "schema", Key(sc).String(), "duration", time.Since(now).String())
	return nil
}

func (l *Loader) acquire(ctx context.Context, cfg *config.SchemaConfig) error {
	select {
	case l.slots <- struct{}{}:
		return nil
	default:
	}
	schema := SchemaKey{Name: cfg.Name, Vendor: cfg.Vendor, Version: cfg.Version}.String()
	logger.FromContext(ctx).Info("waiting for other schemas to load", "schema", schema, "max-parallel-loads", cap(l.slots))
	select {
	case l.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		// gRPC gets the status code from the wrapped error
		return fmt.Errorf("schema %s was not loaded, it was still waiting for other schemas to load: %w", schema, ctx.Err())
	}
}
