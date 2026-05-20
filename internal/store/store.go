package store

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type Row map[string]string

type Table struct {
	Columns []string
	Rows    map[string]Row // key = primary key value (column "id" or first column)
	nextID  int
}

type Database struct {
	Tables map[string]*Table
}

type Store struct {
	mu    sync.RWMutex
	dbs   map[string]*Database
}

func New() *Store {
	return &Store{dbs: make(map[string]*Database)}
}

func (s *Store) CreateDB(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.dbs[name]; ok {
		return fmt.Errorf("database %q already exists", name)
	}
	s.dbs[name] = &Database{Tables: make(map[string]*Table)}
	return nil
}

func (s *Store) DropDB(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.dbs[name]; !ok {
		return fmt.Errorf("database %q not found", name)
	}
	delete(s.dbs, name)
	return nil
}

func (s *Store) CreateTable(db, table string, columns []string) error {
	if len(columns) == 0 {
		return fmt.Errorf("table must have at least one column")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.dbLocked(db)
	if err != nil {
		return err
	}
	if _, ok := d.Tables[table]; ok {
		return fmt.Errorf("table %q already exists", table)
	}
	d.Tables[table] = &Table{
		Columns: append([]string(nil), columns...),
		Rows:    make(map[string]Row),
		nextID:  1,
	}
	return nil
}

func (s *Store) DeleteTable(db, table string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.dbLocked(db)
	if err != nil {
		return err
	}
	if _, ok := d.Tables[table]; !ok {
		return fmt.Errorf("table %q not found", table)
	}
	delete(d.Tables, table)
	return nil
}

func (s *Store) Insert(db, table string, row Row) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.tableLocked(db, table)
	if err != nil {
		return "", err
	}
	pk, rowCopy, err := t.assignKey(row)
	if err != nil {
		return "", err
	}
	if _, exists := t.Rows[pk]; exists {
		return "", fmt.Errorf("row with key %q already exists", pk)
	}
	t.Rows[pk] = rowCopy
	return pk, nil
}

func (s *Store) Select(db, table string) ([]Row, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, err := s.tableLocked(db, table)
	if err != nil {
		return nil, err
	}
	out := make([]Row, 0, len(t.Rows))
	keys := sortedKeys(t.Rows)
	for _, k := range keys {
		out = append(out, copyRow(t.Rows[k]))
	}
	return out, nil
}

func (s *Store) Update(db, table, key string, row Row) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.tableLocked(db, table)
	if err != nil {
		return err
	}
	existing, ok := t.Rows[key]
	if !ok {
		return fmt.Errorf("row %q not found", key)
	}
	for k, v := range row {
		if k == pkColumn(t) {
			continue
		}
		if colIndex(t.Columns, k) < 0 {
			return fmt.Errorf("unknown column %q", k)
		}
		existing[k] = v
	}
	t.Rows[key] = existing
	return nil
}

func (s *Store) Delete(db, table, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.tableLocked(db, table)
	if err != nil {
		return err
	}
	if _, ok := t.Rows[key]; !ok {
		return fmt.Errorf("row %q not found", key)
	}
	delete(t.Rows, key)
	return nil
}

func (s *Store) Search(db, table, column, value string) ([]Row, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, err := s.tableLocked(db, table)
	if err != nil {
		return nil, err
	}
	if colIndex(t.Columns, column) < 0 {
		return nil, fmt.Errorf("unknown column %q", column)
	}
	var out []Row
	for _, k := range sortedKeys(t.Rows) {
		r := t.Rows[k]
		if strings.EqualFold(r[column], value) {
			out = append(out, copyRow(r))
		}
	}
	return out, nil
}

func (s *Store) ListDBs() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	names := make([]string, 0, len(s.dbs))
	for n := range s.dbs {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func (s *Store) ListTables(db string) ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, err := s.dbLocked(db)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(d.Tables))
	for n := range d.Tables {
		names = append(names, n)
	}
	sort.Strings(names)
	return names, nil
}

func (s *Store) dbLocked(name string) (*Database, error) {
	d, ok := s.dbs[name]
	if !ok {
		return nil, fmt.Errorf("database %q not found", name)
	}
	return d, nil
}

func (s *Store) tableLocked(db, table string) (*Table, error) {
	d, err := s.dbLocked(db)
	if err != nil {
		return nil, err
	}
	t, ok := d.Tables[table]
	if !ok {
		return nil, fmt.Errorf("table %q not found", table)
	}
	return t, nil
}

func (t *Table) assignKey(row Row) (string, Row, error) {
	pk := pkColumn(t)
	rowCopy := copyRow(row)
	for _, c := range t.Columns {
		if _, ok := rowCopy[c]; !ok {
			rowCopy[c] = ""
		}
	}
	if v, ok := rowCopy[pk]; ok && v != "" {
		return v, rowCopy, nil
	}
	id := strconv.Itoa(t.nextID)
	t.nextID++
	rowCopy[pk] = id
	return id, rowCopy, nil
}

func pkColumn(t *Table) string {
	if colIndex(t.Columns, "id") >= 0 {
		return "id"
	}
	return t.Columns[0]
}

func colIndex(cols []string, name string) int {
	for i, c := range cols {
		if strings.EqualFold(c, name) {
			return i
		}
	}
	return -1
}

func copyRow(r Row) Row {
	out := make(Row, len(r))
	for k, v := range r {
		out[k] = v
	}
	return out
}

func sortedKeys(m map[string]Row) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
