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

package store_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sdcio/schema-server/pkg/config"
	"github.com/sdcio/schema-server/pkg/store"
)

type compiled struct{ store.CompiledSchema }

func (compiled) Config() *config.SchemaConfig { return &config.SchemaConfig{} }

func compile(context.Context, *config.SchemaConfig) (store.CompiledSchema, error) {
	return compiled{}, nil
}

func save(store.CompiledSchema) error { return nil }

func TestLoader_Limit(t *testing.T) {
	for name, tt := range map[string]struct {
		opts []store.Option
		want int
	}{
		"default":  {nil, 2},
		"not set":  {[]store.Option{store.WithMaxParallelLoads(0)}, 2},
		"one":      {[]store.Option{store.WithMaxParallelLoads(1)}, 1},
		"three":    {[]store.Option{store.WithMaxParallelLoads(3)}, 3},
		"negative": {[]store.Option{store.WithMaxParallelLoads(-1)}, 2},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				compiling, saving := make(chan struct{}), make(chan struct{})
				started, done := make(chan struct{}, 10), make(chan error, 10)
				l := store.NewLoader(append(tt.opts, store.WithCompiler(
					func(ctx context.Context, cfg *config.SchemaConfig) (store.CompiledSchema, error) {
						started <- struct{}{}
						<-compiling
						return compile(ctx, cfg)
					}))...)
				for i := range cap(done) {
					go func() {
						done <- l.Load(t.Context(), &config.SchemaConfig{Name: strconv.Itoa(i)},
							func(store.CompiledSchema) error { <-saving; return nil })
					}()
				}
				synctest.Wait()
				if got := len(started); got != tt.want {
					t.Errorf("%d schemas compile at once, want %d", got, tt.want)
				}
				close(compiling)
				synctest.Wait()
				if got := len(started); got != tt.want {
					t.Errorf("%d schemas are loaded before the first is saved, want %d", got, tt.want)
				}
				close(saving)
				for range cap(done) {
					if err := <-done; err != nil {
						t.Error(err)
					}
				}
			})
		})
	}
}

func TestLoader_StopWaiting(t *testing.T) {
	for name, tt := range map[string]struct {
		context func(context.Context) (context.Context, context.CancelFunc)
		want    error
	}{
		"cancelled": {func(ctx context.Context) (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(ctx)
			time.AfterFunc(time.Minute, cancel)
			return ctx, cancel
		}, context.Canceled},
		"time limit": {func(ctx context.Context) (context.Context, context.CancelFunc) {
			return context.WithTimeout(ctx, time.Minute)
		}, context.DeadlineExceeded},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := store.NewLoader(store.WithMaxParallelLoads(1), store.WithCompiler(compile))
				release, first := make(chan struct{}), make(chan error)
				go func() {
					first <- l.Load(t.Context(), &config.SchemaConfig{Name: "first"},
						func(store.CompiledSchema) error { <-release; return nil })
				}()
				synctest.Wait()

				ctx, cancel := tt.context(t.Context())
				defer cancel()
				start := time.Now()
				err := l.Load(ctx, &config.SchemaConfig{Name: "second", Vendor: "v", Version: "1"},
					func(store.CompiledSchema) error { t.Error("the schema was loaded"); return nil })
				if !errors.Is(err, tt.want) || !strings.Contains(err.Error(), "waiting") ||
					!strings.Contains(err.Error(), "second@v@1") {
					t.Errorf("error = %v, want %v with the schema and that it was waiting", err, tt.want)
				}
				if got := time.Since(start); got != time.Minute {
					t.Errorf("waited for %v", got)
				}

				close(release)
				if err := <-first; err != nil {
					t.Error(err)
				}
				if err := l.Load(t.Context(), &config.SchemaConfig{}, save); err != nil {
					t.Errorf("Load() after the first schema: %v", err)
				}
			})
		})
	}
}

func TestLoader_FreesSlot(t *testing.T) {
	want := errors.New("failed")
	fail := true
	l := store.NewLoader(store.WithMaxParallelLoads(1), store.WithCompiler(
		func(ctx context.Context, cfg *config.SchemaConfig) (store.CompiledSchema, error) {
			if fail {
				return nil, want
			}
			return compile(ctx, cfg)
		}))
	// a load that has to wait fails at once
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := l.Load(ctx, &config.SchemaConfig{}, save); !errors.Is(err, want) {
		t.Errorf("error of the compiler = %v", err)
	}
	fail = false
	if err := l.Load(ctx, &config.SchemaConfig{}, func(store.CompiledSchema) error { return want }); !errors.Is(err, want) {
		t.Errorf("error of save = %v", err)
	}
	if err := l.Load(ctx, &config.SchemaConfig{}, save); err != nil {
		t.Errorf("Load() after failed ones: %v", err)
	}
}
