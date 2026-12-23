// Copyright 2024 Nokia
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

package persiststore

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	badger "github.com/dgraph-io/badger/v4"
	"github.com/dgraph-io/badger/v4/options"
	"github.com/jellydator/ttlcache/v3"
	"github.com/sdcio/logger"
	sdcpb "github.com/sdcio/sdc-protos/sdcpb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/sdcio/schema-server/pkg/config"
	"github.com/sdcio/schema-server/pkg/schema"
	"github.com/sdcio/schema-server/pkg/store"
	"github.com/sdcio/schema-server/pkg/utils"
)

const (
	schemasPrefix       uint8 = 1
	schemaObjectsPrefix uint8 = 2
	versionPrefix       uint8 = 3
	//
	schemaNameSep = "@"
)

// unsupportedValue is what the db has for an unsupported node in place of its
// SchemaElem. It is no valid protobuf, so a release that does not know it returns
// an error and not an empty node.
var unsupportedValue = []byte{0}

var (
	schemaNameSepByte = []byte(schemaNameSep)
	ErrKeyNotFound    = errors.New("key not found")
)

type cacheKey struct {
	store.SchemaKey
	Path string
}

type persistStore struct {
	path                 string
	cacheWithDescription bool
	readOnly             bool
	cfn                  context.CancelFunc
	db                   *badger.DB
	cache                *ttlcache.Cache[cacheKey, *sdcpb.GetSchemaResponse]
	loader               *store.Loader
	// cacheFill is read locked from reading the db until the answer is cached,
	// so that no lookup can put an old answer back after its schema was dropped.
	cacheFill sync.RWMutex
	// changes has a *sync.Mutex for each store.SchemaKey. Whoever writes or
	// removes the nodes of a schema holds it.
	changes sync.Map
}

func New(ctx context.Context, p string, cfg *config.SchemaPersistStoreCacheConfig, readOnly bool, opts ...store.Option) (store.Store, error) {
	s := &persistStore{path: p, loader: store.NewLoader(opts...)}
	var err error
	s.readOnly = readOnly

	s.db, err = s.openDB(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.checkVersion(); err != nil {
		s.cfn()
		return nil, errors.Join(err, s.db.Close())
	}
	if !readOnly {
		if err := s.removeStrayNodes(ctx); err != nil {
			// only a waste of space, because AddSchema removes them too
			logger.FromContext(ctx).Error(err, "failed to remove the nodes of incomplete schemas", "path", p)
		}
	}
	// without cache
	if cfg == nil {
		return s, nil
	}
	// with cache
	s.cacheWithDescription = cfg.WithDescription
	s.cache = ttlcache.New[cacheKey, *sdcpb.GetSchemaResponse](
		ttlcache.WithTTL[cacheKey, *sdcpb.GetSchemaResponse](cfg.TTL),
		ttlcache.WithCapacity[cacheKey, *sdcpb.GetSchemaResponse](cfg.Capacity),
	)
	// start cache cleanup
	go s.cache.Start()
	return s, nil
}

func (s *persistStore) IsReadOnly() bool {
	return s.readOnly
}

func (s *persistStore) GetSchema(ctx context.Context, req *sdcpb.GetSchemaRequest) (*sdcpb.GetSchemaResponse, error) {
	sck := store.SchemaKey{
		Name:    req.GetSchema().GetName(),
		Vendor:  req.GetSchema().GetVendor(),
		Version: req.GetSchema().GetVersion(),
	}
	if !s.HasSchema(sck) {
		return nil, fmt.Errorf("unknown schema %v", req.GetSchema())
	}
	return s.getSchema(ctx, req, sck)
}

func (s *persistStore) HasSchema(sck store.SchemaKey) bool {
	k := buildSchemaKey(sck)
	err := s.db.View(func(txn *badger.Txn) error {
		item, err := txn.Get(k)
		if err != nil {
			return err
		}
		if item == nil {
			return ErrKeyNotFound
		}
		return nil
	})
	return err == nil
}

func (s *persistStore) ListSchema(ctx context.Context, req *sdcpb.ListSchemaRequest) (*sdcpb.ListSchemaResponse, error) {
	rs := &sdcpb.ListSchemaResponse{
		Schema: []*sdcpb.Schema{},
	}
	log := logger.FromContext(ctx)
	err := s.db.View(func(txn *badger.Txn) error {
		opts := badger.DefaultIteratorOptions
		opts.PrefetchValues = false
		it := txn.NewIterator(opts)
		defer it.Close()

		for it.Seek([]byte{schemasPrefix}); it.ValidForPrefix([]byte{schemasPrefix}); it.Next() {
			item := it.Item()
			parts := bytes.SplitN(item.Key()[1:], schemaNameSepByte, 3)
			if len(parts) != 3 {
				log.Error(nil, "unexpected schema key format", "key", item.Key())
				continue
			}
			schema := &sdcpb.Schema{
				Name:    string(parts[0]),
				Vendor:  string(parts[1]),
				Version: string(parts[2]),
			}
			rs.Schema = append(rs.Schema, schema)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rs, nil
}

func (s *persistStore) Close() error {
	if s.cache != nil {
		s.cache.Stop()
	}
	return s.db.Close()
}

func (s *persistStore) GetSchemaDetails(ctx context.Context, req *sdcpb.GetSchemaDetailsRequest) (*sdcpb.GetSchemaDetailsResponse, error) {
	rs := &sdcpb.GetSchemaDetailsResponse{
		Schema:    req.GetSchema(),
		File:      []string{},
		Directory: []string{},
		Exclude:   []string{},
	}
	err := s.db.View(func(txn *badger.Txn) error {
		k := buildSchemaKey(store.SchemaKey{
			Name:    req.GetSchema().GetName(),
			Vendor:  req.GetSchema().GetVendor(),
			Version: req.GetSchema().GetVersion(),
		})
		item, err := txn.Get(k)
		if err != nil {
			return err
		}
		val, err := item.ValueCopy(nil)
		if err != nil {
			return err
		}
		cfg := map[string][]string{}
		err = json.Unmarshal(val, &cfg)
		if err != nil {
			return err
		}
		rs.File = cfg["files"]
		rs.Directory = cfg["directories"]
		rs.Exclude = cfg["excludes"]
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rs, nil
}

func (s *persistStore) CreateSchema(ctx context.Context, req *sdcpb.CreateSchemaRequest) (*sdcpb.CreateSchemaResponse, error) {
	reqSchema := req.GetSchema()
	if reqSchema == nil {
		return nil, status.Error(codes.InvalidArgument, "missing schema details")
	}
	// fail if the schema already exists
	if s.HasSchema(store.SchemaKey{
		Name:    req.GetSchema().GetName(),
		Vendor:  req.GetSchema().GetVendor(),
		Version: req.GetSchema().GetVersion(),
	}) {
		return nil, status.Errorf(codes.InvalidArgument, "schema %v already exists", reqSchema)
	}
	switch {
	// case req.GetSchema().GetName() == "":
	// 	return nil, status.Error(codes.InvalidArgument, "missing schema name")
	case req.GetSchema().GetVendor() == "":
		return nil, status.Error(codes.InvalidArgument, "missing schema vendor")
	case req.GetSchema().GetVersion() == "":
		return nil, status.Error(codes.InvalidArgument, "missing schema version")
	}
	err := s.LoadSchema(ctx,
		&config.SchemaConfig{
			Name:        req.GetSchema().GetName(),
			Vendor:      req.GetSchema().GetVendor(),
			Version:     req.GetSchema().GetVersion(),
			Files:       req.GetFile(),
			Directories: req.GetDirectory(),
			Excludes:    req.GetExclude(),
		},
	)
	if err != nil {
		return nil, err
	}
	return &sdcpb.CreateSchemaResponse{
		Schema: reqSchema,
	}, nil
}

func (s *persistStore) ReloadSchema(ctx context.Context, req *sdcpb.ReloadSchemaRequest) (*sdcpb.ReloadSchemaResponse, error) {
	details, err := s.GetSchemaDetails(ctx, &sdcpb.GetSchemaDetailsRequest{
		Schema: req.GetSchema(),
	})
	if err != nil {
		return nil, err
	}
	err = s.loader.Load(ctx,
		&config.SchemaConfig{
			Name:        req.GetSchema().GetName(),
			Vendor:      req.GetSchema().GetVendor(),
			Version:     req.GetSchema().GetVersion(),
			Files:       details.GetFile(),
			Directories: details.GetDirectory(),
			Excludes:    details.GetExclude(),
		},
		func(sc store.CompiledSchema) error {
			defer s.lockSchema(store.Key(sc))()
			// it can be deleted while it compiles
			if !s.HasSchema(store.Key(sc)) {
				return status.Errorf(codes.InvalidArgument, "schema %v does not exist", req.GetSchema())
			}
			return s.replaceSchema(sc)
		},
	)
	if err != nil {
		return nil, err
	}
	return &sdcpb.ReloadSchemaResponse{}, nil
}

func (s *persistStore) DeleteSchema(ctx context.Context, req *sdcpb.DeleteSchemaRequest) (*sdcpb.DeleteSchemaResponse, error) {
	reqSchema := req.GetSchema()
	if reqSchema == nil {
		return nil, status.Error(codes.InvalidArgument, "missing schema details")
	}
	switch {
	// case req.GetSchema().GetName() == "":
	// 	return nil, status.Error(codes.InvalidArgument, "missing schema name")
	case req.GetSchema().GetVendor() == "":
		return nil, status.Error(codes.InvalidArgument, "missing schema vendor")
	case req.GetSchema().GetVersion() == "":
		return nil, status.Error(codes.InvalidArgument, "missing schema version")
	}
	schemaKey := store.SchemaKey{Name: reqSchema.Name, Vendor: reqSchema.Vendor, Version: reqSchema.Version}
	notFound := status.Errorf(codes.InvalidArgument, "schema %v does not exist", reqSchema)
	// lockSchema keeps an entry for each key, so names from clients must not reach it
	if !s.HasSchema(schemaKey) {
		return nil, notFound
	}
	defer s.lockSchema(schemaKey)()
	// someone else can have deleted it while this waited
	if !s.HasSchema(schemaKey) {
		return nil, notFound
	}
	if err := s.removeSchema(schemaKey); err != nil {
		return nil, err
	}
	return &sdcpb.DeleteSchemaResponse{}, nil
}

// lockSchema waits until no one else changes the schema, and returns the function to unlock it.
func (s *persistStore) lockSchema(sck store.SchemaKey) func() {
	mu, _ := s.changes.LoadOrStore(sck, new(sync.Mutex))
	mu.(*sync.Mutex).Lock()
	return mu.(*sync.Mutex).Unlock
}

// removeSchema removes a schema, or what is left of one that was not saved completely.
// The schema key goes first, so that a schema in the store always has all its nodes.
// If the removal stops after that, New or the next load of the schema completes it.
func (s *persistStore) removeSchema(sck store.SchemaKey) error {
	// also after an error, part of the schema may be gone by then
	defer s.dropCached(sck)
	err := s.db.Update(func(txn *badger.Txn) error {
		return txn.Delete(buildSchemaKey(sck))
	})
	if err != nil {
		return err
	}
	return s.deleteKeys(nodesPrefix(sck), nil)
}

// removeStrayNodes removes the nodes that have no schema key. A process that is
// killed while it saves or deletes a schema leaves them.
func (s *persistStore) removeStrayNodes(ctx context.Context) error {
	list, err := s.ListSchema(ctx, &sdcpb.ListSchemaRequest{})
	if err != nil {
		return err
	}
	keep := make([][]byte, 0, len(list.GetSchema()))
	for _, sc := range list.GetSchema() {
		keep = append(keep, nodesPrefix(store.SchemaKey{Name: sc.GetName(), Vendor: sc.GetVendor(), Version: sc.GetVersion()}))
	}
	return s.deleteKeys([]byte{schemaObjectsPrefix}, keep)
}

// deleteKeys deletes the keys with a prefix, except those that also have one of the prefixes in keep.
// It does not use DropPrefix of Badger, which makes all other writes fail while it runs.
func (s *persistStore) deleteKeys(prefix []byte, keep [][]byte) error {
	wb := s.db.NewWriteBatch()
	defer wb.Cancel()
	err := s.db.View(func(txn *badger.Txn) error {
		opts := badger.DefaultIteratorOptions
		opts.PrefetchValues = false
		opts.Prefix = prefix
		it := txn.NewIterator(opts)
		defer it.Close()
		it.Rewind()
		for it.Valid() {
			key := it.Item().KeyCopy(nil)
			i := slices.IndexFunc(keep, func(p []byte) bool { return bytes.HasPrefix(key, p) })
			if i >= 0 {
				// no name has the byte 0xff, because it is not valid in UTF-8
				it.Seek(append(slices.Clone(keep[i]), 0xff))
				continue
			}
			if err := wb.Delete(key); err != nil {
				return err
			}
			it.Next()
		}
		return nil
	})
	if err != nil {
		return err
	}
	return wb.Flush()
}

// dropCached removes the cached answers of a schema.
// It must run after the schema was deleted from the db.
func (s *persistStore) dropCached(sck store.SchemaKey) {
	if s.cache == nil {
		return
	}
	s.cacheFill.Lock()
	defer s.cacheFill.Unlock()
	for _, k := range s.cache.Keys() {
		if k.SchemaKey == sck {
			s.cache.Delete(k)
		}
	}
}

func (s *persistStore) LoadSchema(ctx context.Context, cfg *config.SchemaConfig) error {
	return s.loader.Load(ctx, cfg, s.AddSchema)
}

// AddSchema saves a schema, in place of the one with the same key if there is one.
func (s *persistStore) AddSchema(sc store.CompiledSchema) error {
	defer s.lockSchema(store.Key(sc))()
	return s.replaceSchema(sc)
}

// replaceSchema needs the lock of the schema.
func (s *persistStore) replaceSchema(sc store.CompiledSchema) error {
	sck := store.Key(sc)
	if s.HasSchema(sck) {
		// a new schema with nodes that cannot be saved must not cost the old one
		err := sc.Walk(func(_ []string, e *sdcpb.SchemaElem) error {
			_, err := proto.Marshal(e)
			return err
		})
		if err != nil {
			return err
		}
	}
	// also without a schema, there can be nodes of a load that did not finish
	if err := s.removeSchema(sck); err != nil {
		return err
	}
	if err := s.writeSchema(sc); err != nil {
		if removeErr := s.removeSchema(sck); removeErr != nil {
			return errors.Join(err, fmt.Errorf("removing the incomplete schema %s failed: %w", sck, removeErr))
		}
		return err
	}
	return nil
}

// writeSchema leaves nodes in the db if it fails, because a WriteBatch commits
// whenever a transaction is full.
func (s *persistStore) writeSchema(sc store.CompiledSchema) error {
	sck := store.Key(sc)
	wb := s.db.NewWriteBatch()
	defer wb.Cancel()

	err := sc.Walk(func(path []string, e *sdcpb.SchemaElem) error {
		return s.addSchemaElem(wb, sck, path, e)
	})
	if err != nil {
		return err
	}
	for path := range sc.Unsupported() {
		if err := wb.Set(buildEntryKey(sck, path), unsupportedValue); err != nil {
			return err
		}
	}
	if err := wb.Flush(); err != nil {
		return err
	}
	// not in the batch, the key must not be there if some nodes are missing
	cfg := sc.Config()
	return s.addSchema(sck,
		map[string][]string{
			"files":       cfg.Files,
			"directories": cfg.Directories,
			"excludes":    cfg.Excludes,
		})
}

func (s *persistStore) GetSchemaElements(ctx context.Context, req *sdcpb.GetSchemaRequest) (chan *sdcpb.SchemaElem, error) {
	reqSchema := req.GetSchema()
	if reqSchema == nil {
		return nil, status.Error(codes.InvalidArgument, "missing schema details")
	}

	sck := store.SchemaKey{Name: reqSchema.Name, Vendor: reqSchema.Vendor, Version: reqSchema.Version}
	if !s.HasSchema(sck) {
		return nil, status.Errorf(codes.InvalidArgument, "unknown schema %v", reqSchema)
	}
	// verify the path exists in the schema
	rsp, err := s.getSchema(ctx, req, sck)
	if err != nil {
		return nil, err
	}
	sch := make(chan *sdcpb.SchemaElem, 1)
	// if the path has a single element,
	// that's the schema elem we used to verify the
	// path validity.
	// send it and close the channel
	if len(req.GetPath().GetElem()) == 1 {
		sch <- rsp.GetSchema()
		close(sch)
		return sch, nil
	}

	log := logger.FromContext(ctx)
	go func() {
		defer close(sch)
		for i := 0; i < len(req.GetPath().GetElem()); i++ {
			sp := &sdcpb.Path{Elem: make([]*sdcpb.PathElem, 0, i+1)}
			for j := 0; j < i+1; j++ {
				sp.Elem = append(sp.Elem, &sdcpb.PathElem{Name: req.GetPath().GetElem()[j].GetName()})
			}
			rsp, err := s.getSchema(ctx, &sdcpb.GetSchemaRequest{
				Path:            sp,
				Schema:          reqSchema,
				ValidateKeys:    req.GetValidateKeys(),
				WithDescription: req.GetWithDescription(),
			}, sck)
			if err != nil {
				log.Error(err, "failed getting entries from schema")
			}
			select {
			case <-ctx.Done():
				return
			case sch <- rsp.GetSchema():
			}
		}
	}()

	return sch, nil
}

func (s *persistStore) ToPath(ctx context.Context, req *sdcpb.ToPathRequest) (*sdcpb.ToPathResponse, error) {
	reqSchema := req.GetSchema()
	if reqSchema == nil {
		return nil, status.Error(codes.InvalidArgument, "missing schema details")
	}

	sck := store.SchemaKey{Name: reqSchema.Name, Vendor: reqSchema.Vendor, Version: reqSchema.Version}
	if !s.HasSchema(sck) {
		return nil, status.Errorf(codes.InvalidArgument, "unknown schema %v", reqSchema)
	}
	numPathElems := len(req.GetPathElement())
	p := &sdcpb.Path{
		Elem: make([]*sdcpb.PathElem, 0, numPathElems),
	}
	i := 0
OUTER:
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			if i >= numPathElems {
				break OUTER
			}
			p.Elem = append(p.Elem, &sdcpb.PathElem{Name: req.PathElement[i]})
			if i >= numPathElems-1 {
				break OUTER
			}
			rsp, err := s.getSchema(ctx, &sdcpb.GetSchemaRequest{
				Path:            p,
				Schema:          req.GetSchema(),
				ValidateKeys:    false,
				WithDescription: false,
			}, sck)
			if err != nil {
				return nil, err
			}

			switch rsp.GetSchema().Schema.(type) {
			case *sdcpb.SchemaElem_Container:
				keys := rsp.GetSchema().GetContainer().GetKeys()
				if numValues := numPathElems - (i + 1); numValues < len(keys) {
					missing := make([]string, 0, len(keys)-numValues)
					for _, schemaKey := range keys[numValues:] {
						missing = append(missing, schemaKey.GetName())
					}
					return nil, status.Errorf(codes.InvalidArgument, "list %q: missing value for key(s): %s",
						req.GetPathElement()[i], strings.Join(missing, ", "))
				}
				p.Elem[len(p.GetElem())-1].Key = make(map[string]string, len(keys))
				// the values are in the order of the key statement
				for _, schemaKey := range keys {
					p.Elem[len(p.GetElem())-1].Key[schemaKey.GetName()] = req.GetPathElement()[i+1]
					i++
				}
			case *sdcpb.SchemaElem_Field:
			case *sdcpb.SchemaElem_Leaflist:
				name := p.Elem[len(p.GetElem())-1].GetName()
				if p.Elem[len(p.GetElem())-1].Key == nil {
					p.Elem[len(p.GetElem())-1].Key = make(map[string]string)
				}
				p.Elem[len(p.GetElem())-1].Key[name] = req.PathElement[i+1]
				i++
			}
			//
			i++
		}
	}
	if numPathElems-1 > i {
		return nil, fmt.Errorf("unknown PathElement(s): %s", req.GetPathElement()[i:])
	}
	// validate final path
	_, err := s.getSchema(ctx, &sdcpb.GetSchemaRequest{
		Path:            p,
		Schema:          req.GetSchema(),
		ValidateKeys:    false,
		WithDescription: false,
	}, sck)
	if err != nil {
		return nil, err
	}
	return &sdcpb.ToPathResponse{Path: p}, nil
}

func (s *persistStore) ExpandPath(ctx context.Context, req *sdcpb.ExpandPathRequest) (*sdcpb.ExpandPathResponse, error) {
	p := req.GetPath()
	// a request without a path asks for the root, like one with an empty path
	if p == nil {
		p = &sdcpb.Path{}
	}
	// does the path exist ?
	rsp, err := s.GetSchema(ctx, &sdcpb.GetSchemaRequest{
		Path:   p,
		Schema: req.GetSchema(),
	})
	if err != nil {
		return nil, err
	}
	// final response
	pRsp := &sdcpb.ExpandPathResponse{
		Path:  []*sdcpb.Path{},
		Xpath: []string{},
	}

	switch rsp := rsp.GetSchema().Schema.(type) {
	case *sdcpb.SchemaElem_Container:
		pp := proto.Clone(p).(*sdcpb.Path)
		if pp.Elem == nil {
			pp.Elem = make([]*sdcpb.PathElem, 0, 1)
		}
		// add keys to the last path element
		for _, key := range rsp.Container.GetKeys() {
			// pp = proto.Clone(pp).(*sdcpb.Path)
			if pp.GetElem()[len(pp.GetElem())-1].GetKey() == nil {
				pp.Elem[len(pp.GetElem())-1].Key = make(map[string]string)
			}
			pp.Elem[len(pp.GetElem())-1].Key[key.Name] = "*"
			// DO NOT ADD paths with keys as leaves (this can be done client side)
		}
		// add fields (YANG leaf)
		for _, field := range rsp.Container.GetFields() {
			pp := proto.Clone(pp).(*sdcpb.Path)
			if pp.Elem == nil {
				pp.Elem = make([]*sdcpb.PathElem, 0, 1)
			}
			pp.Elem = append(pp.Elem, &sdcpb.PathElem{Name: field.Name})
			addPath(pRsp, pp, req.GetDataType(), field.IsState, req.GetXpath())
		}
		// add leaf-lists
		for _, lf := range rsp.Container.GetLeaflists() {
			pp := proto.Clone(pp).(*sdcpb.Path)
			if pp.Elem == nil {
				pp.Elem = make([]*sdcpb.PathElem, 0, 1)
			}
			pp.Elem = append(pp.Elem, &sdcpb.PathElem{Name: lf.Name})
			addPath(pRsp, pp, req.GetDataType(), lf.IsState, req.GetXpath())
		}
		// add containers(YANG container, list, choice, case,...)
		for _, child := range rsp.Container.GetChildren() {
			pp := proto.Clone(pp).(*sdcpb.Path)
			if pp.Elem == nil {
				pp.Elem = make([]*sdcpb.PathElem, 0, 1)
			}
			pp.Elem = append(pp.Elem, &sdcpb.PathElem{Name: child})
			expRsp, err := s.ExpandPath(ctx, &sdcpb.ExpandPathRequest{
				Path:     pp,
				Schema:   req.GetSchema(),
				DataType: req.GetDataType(),
				Xpath:    req.GetXpath(),
			})
			if err != nil {
				return nil, err
			}
			pRsp.Path = append(pRsp.Path, expRsp.Path...)
			pRsp.Xpath = append(pRsp.Xpath, expRsp.Xpath...)
		}
	case *sdcpb.SchemaElem_Field:
		addPath(pRsp, p, req.GetDataType(), rsp.Field.IsState, req.GetXpath())
	case *sdcpb.SchemaElem_Leaflist:
		addPath(pRsp, p, req.GetDataType(), rsp.Leaflist.IsState, req.GetXpath())
	}
	return pRsp, nil
}

// addPath adds path p to response rsp based on the requested dataType and the schema object isState value
func addPath(rsp *sdcpb.ExpandPathResponse, p *sdcpb.Path, dt sdcpb.DataType, isState, xpath bool) {
	switch dt {
	case sdcpb.DataType_ALL:
	case sdcpb.DataType_CONFIG:
		if isState {
			return
		}
	case sdcpb.DataType_STATE:
		if !isState {
			return
		}
	}
	if xpath {
		rsp.Xpath = append(
			rsp.Xpath,
			utils.ToXPath(p, false),
		)
		return
	}
	rsp.Path = append(rsp.Path, p)
}

// helpers
func (s *persistStore) addSchemaElem(wb *badger.WriteBatch, sck store.SchemaKey, path []string, e *sdcpb.SchemaElem) error {
	// the root has no path, but a key needs one
	if len(path) == 0 {
		path = []string{schema.RootName}
	}
	b, err := proto.Marshal(e)
	if err != nil {
		return err
	}
	return wb.Set(buildEntryKey(sck, path), b)
}

// save schema name with prefix 1
func (s *persistStore) addSchema(sck store.SchemaKey, cfg map[string][]string) error {
	v, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return s.db.Update(func(txn *badger.Txn) error {
		return txn.Set(buildSchemaKey(sck), v)
	})
}

func buildSchemaKey(sck store.SchemaKey) []byte {
	k := []byte(schemaKeyString(sck))
	k = append(k, 0)
	copy(k[1:], k[:len(k)-1])
	k[0] = schemasPrefix
	return k
}

// nodesPrefix returns what the keys of all nodes of a schema start with.
func nodesPrefix(sck store.SchemaKey) []byte {
	return buildEntryKey(sck, []string{""})
}

func buildEntryKey(sc store.SchemaKey, pes []string) []byte {
	sb := &bytes.Buffer{}
	sb.WriteByte(schemaObjectsPrefix)
	sb.WriteString(schemaKeyString(sc))
	sb.WriteString(":::")
	sb.WriteString(pes[0])
	if len(pes) == 1 {
		return sb.Bytes()
	}
	sb.WriteString(":::")
	for _, pe := range pes[1:] {
		sb.WriteString("/" + pe)
	}
	return sb.Bytes()
}

func schemaKeyString(sc store.SchemaKey) string {
	return sc.Name + "@" + sc.Vendor + "@" + sc.Version
}

func (s *persistStore) openDB(ctx context.Context) (*badger.DB, error) {
	opts := badger.DefaultOptions(s.path).
		WithLoggingLevel(badger.WARNING).
		WithCompression(options.None).
		WithBlockCacheSize(0).
		WithReadOnly(s.readOnly)

	ctx, s.cfn = context.WithCancel(ctx)

	bdb, err := badger.Open(opts)
	if err != nil {
		return nil, err
	}

	log := logger.FromContext(ctx)
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			again:
				log.V(logger.VDebug).Info("running value log GC", "path", s.path)
				err = bdb.RunValueLogGC(0.7)
				if err == nil {
					goto again
				}
				log.V(logger.VDebug).Info("value log GC finished", "path", s.path, "error", err)
			}
		}
	}()
	return bdb, nil
}

func (s *persistStore) getModules(sc store.SchemaKey) ([]string, error) {
	txn := s.db.NewTransaction(false)
	defer txn.Discard()
	return getModules(txn, sc)
}

func getModules(txn *badger.Txn, sc store.SchemaKey) ([]string, error) {
	k := buildEntryKey(sc, []string{schema.RootName})
	item, err := txn.Get(k)
	if err != nil {
		return nil, err
	}
	val, err := item.ValueCopy(nil)
	if err != nil {
		return nil, err
	}
	se := &sdcpb.SchemaElem{}
	err = proto.Unmarshal(val, se)
	if err != nil {
		return nil, err
	}
	return se.GetContainer().GetChildren(), nil
}

func (s *persistStore) getSchema(_ context.Context, req *sdcpb.GetSchemaRequest, sck store.SchemaKey) (*sdcpb.GetSchemaResponse, error) {
	pes := utils.ToStrings(req.GetPath(), false, true)
	cKey := cacheKey{
		SchemaKey: sck,
		Path:      strings.Join(pes, "/"),
	}
	if s.cache != nil {
		if item := s.cache.Get(cKey, ttlcache.WithDisableTouchOnHit[cacheKey, *sdcpb.GetSchemaResponse]()); item != nil {
			// clone it
			rsp := proto.Clone(item.Value()).(*sdcpb.GetSchemaResponse)
			// apply modifiers
			// if the request does not need the description and the
			// cache stores with description, remove it.
			if !req.GetWithDescription() && s.cacheWithDescription {
				return removeDescription(rsp), nil
			}
			return rsp, nil
		}
		s.cacheFill.RLock()
		defer s.cacheFill.RUnlock()
	}
	var err error
	sce := new(sdcpb.SchemaElem)

	// key all i.e "root"
	if lpes := len(pes); lpes == 0 || (lpes == 1 && pes[0] == "") {
		err = s.db.View(func(txn *badger.Txn) error {
			k := buildEntryKey(sck, []string{schema.RootName})
			item, err := txn.Get(k)
			if err != nil {
				return err
			}
			if item == nil {
				return ErrKeyNotFound
			}
			v, err := item.ValueCopy(nil)
			if err != nil {
				return err
			}
			err = proto.Unmarshal(v, sce)
			if err != nil {
				return err
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		return &sdcpb.GetSchemaResponse{Schema: sce}, nil
	}
	moduleName := ""
	if index := strings.Index(pes[0], ":"); index > 0 {
		moduleName = pes[0][:index]
		pes[0] = pes[0][index+1:]
	}
	var modules []string
	// path has module prefix
	if moduleName != "" {
		modules = []string{moduleName}
	} else {
		// path does not have module prefix
		modules, err = s.getModules(sck)
		if err != nil {
			return nil, err
		}
		sort.Slice(modules, func(i, j int) bool {
			return utils.SortModulesAB(modules[i], modules[j], config.DeprioritizedModules)
		})
	}

	npe := make([]string, 1+len(pes))
	copy(npe[1:], pes)
	err = s.db.View(func(txn *badger.Txn) error {
		for _, module := range modules {
			var k []byte
			if npe[1] == module { // query module name
				k = buildEntryKey(sck, npe[1:])
			} else {
				npe[0] = module
				k = buildEntryKey(sck, npe)
			}
			item, err := txn.Get(k)
			if err != nil {
				continue
			}
			if item == nil {
				continue
			}
			v, err := item.ValueCopy(nil)
			if err != nil {
				return err
			}
			// another module can have a supported node with this path
			if bytes.Equal(v, unsupportedValue) {
				continue
			}
			err = proto.Unmarshal(v, sce)
			if err != nil {
				return err
			}
			return nil
		}
		if isUnsupported(txn, sck, modules, pes) {
			return schema.UnsupportedError(strings.Join(pes, "/"))
		}
		return fmt.Errorf("%s: %w", req.GetPath(), ErrKeyNotFound)
	})
	if err != nil {
		return nil, err
	}
	rsp := &sdcpb.GetSchemaResponse{Schema: sce}
	if s.cache != nil {
		s.cache.Set(cKey, rsp, ttlcache.DefaultTTL)
	}
	return &sdcpb.GetSchemaResponse{Schema: sce}, nil
}

// isUnsupported reports whether the node at path, or one around it, is an
// unsupported node of one of the modules. For most modules it reads only one key,
// because they do not have the first node.
func isUnsupported(txn *badger.Txn, sck store.SchemaKey, modules, path []string) bool {
	for _, module := range modules {
		// as in getSchema, the name of the module can also be in the path
		names := path
		if path[0] != module {
			names = append([]string{module}, path...)
		}
		for i := 2; i <= len(names); i++ {
			item, err := txn.Get(buildEntryKey(sck, names[:i]))
			if err != nil {
				break
			}
			unsupported := false
			err = item.Value(func(v []byte) error {
				unsupported = bytes.Equal(v, unsupportedValue)
				return nil
			})
			if err == nil && unsupported {
				return true
			}
		}
	}
	return false
}

func removeDescription(rsp *sdcpb.GetSchemaResponse) *sdcpb.GetSchemaResponse {
	if rsp == nil {
		return nil
	}

	switch rsp.GetSchema().Schema.(type) {
	case *sdcpb.SchemaElem_Container:
		rsp.GetSchema().GetContainer().Description = ""
	case *sdcpb.SchemaElem_Field:
		rsp.GetSchema().GetField().Description = ""
	case *sdcpb.SchemaElem_Leaflist:
		rsp.GetSchema().GetLeaflist().Description = ""
	}
	return rsp
}
