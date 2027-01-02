package versions

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/format/packfile"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/storer"
)

const (
	branch    = plumbing.ReferenceName("refs/heads/main")
	maxLoose  = 500
	maxTitle  = 120
	window    = 10
	committer = "Traefik Manager"
)

const (
	First   = "first"
	Apply   = "apply"
	Undo    = "undo"
	Expired = "expired"
	Restore = "restore"
	File    = "file"
	Main    = "main"
	Back    = "back"
	On      = "on"
)

type Item struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Label  string `json:"label,omitempty"`
	File   string `json:"file,omitempty"`
	Action string `json:"action"`
}

type Version struct {
	ID    string    `json:"id"`
	At    time.Time `json:"at"`
	By    string    `json:"by,omitempty"`
	How   string    `json:"how"`
	Of    time.Time `json:"of,omitzero"`
	Left  []string  `json:"left,omitempty"`
	Items []Item    `json:"items"`
}

type Repo struct {
	Path string

	mu    sync.Mutex
	repo  *git.Repository
	list  []Version
	dirty bool
}

var ErrGone = errors.New("there is no such version")

func (r *Repo) open() error {
	if r.repo != nil {
		return nil
	}
	repo, err := git.PlainOpen(r.Path)
	if errors.Is(err, git.ErrRepositoryNotExists) {
		r.list = nil
		return nil
	}
	if err != nil {
		return err
	}
	list, err := history(repo)
	if err != nil {
		return err
	}
	r.repo, r.list, r.dirty = repo, list, true
	return nil
}

func (r *Repo) create() error {
	if err := r.open(); err != nil || r.repo != nil {
		return err
	}
	if err := os.MkdirAll(r.Path, 0o700); err != nil {
		return err
	}
	repo, err := git.PlainInit(r.Path, true)
	if err != nil {
		return err
	}
	if err := repo.Storer.SetReference(plumbing.NewSymbolicReference(plumbing.HEAD, branch)); err != nil {
		return err
	}
	r.repo = repo
	return nil
}

func history(repo *git.Repository) ([]Version, error) {
	out := []Version{}
	ref, err := repo.Storer.Reference(branch)
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for at := ref.Hash(); at != plumbing.ZeroHash; {
		c, err := object.GetCommit(repo.Storer, at)
		if err != nil {
			return nil, err
		}
		out = append(out, describe(c))
		at = plumbing.ZeroHash
		if len(c.ParentHashes) > 0 {
			at = c.ParentHashes[0]
		}
	}
	return out, nil
}

func describe(c *object.Commit) Version {
	v := Version{}
	title, details, _ := strings.Cut(c.Message, "\n\n")
	if json.Unmarshal([]byte(details), &v) != nil {
		v = Version{How: File, Items: []Item{{Name: title, Action: "edited"}}}
	}
	if v.Items == nil {
		v.Items = []Item{}
	}
	v.ID, v.At = c.Hash.String(), c.Author.When.UTC()
	return v
}

func (r *Repo) List() ([]Version, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.open(); err != nil {
		return nil, err
	}
	return slices.Clone(r.list), nil
}

func (r *Repo) Get(id string) (v, parent Version, err error) {
	list, err := r.List()
	if err != nil {
		return v, parent, err
	}
	i := slices.IndexFunc(list, func(v Version) bool { return v.ID == id })
	if i < 0 {
		return v, parent, ErrGone
	}
	if i+1 < len(list) {
		parent = list[i+1]
	}
	return list[i], parent, nil
}

func (r *Repo) Files(id string) (map[string]string, error) {
	out := map[string]string{}
	if id == "" {
		return out, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.open(); err != nil {
		return nil, err
	}
	if r.repo == nil {
		return nil, ErrGone
	}
	c, err := object.GetCommit(r.repo.Storer, plumbing.NewHash(id))
	if err != nil {
		return nil, err
	}
	t, err := c.Tree()
	if err != nil {
		return nil, err
	}
	w := object.NewTreeWalker(t, true, nil)
	defer w.Close()
	for {
		name, e, err := w.Next()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		if e.Mode.IsFile() {
			out[name] = e.Hash.String()
		}
	}
}

func (r *Repo) Read(hash string) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.open(); err != nil {
		return nil, err
	}
	if r.repo == nil {
		return nil, ErrGone
	}
	b, err := object.GetBlob(r.repo.Storer, plumbing.NewHash(hash))
	if err != nil {
		return nil, err
	}
	in, err := b.Reader()
	if err != nil {
		return nil, err
	}
	defer in.Close()
	return io.ReadAll(in)
}

func Hash(content []byte) string {
	return plumbing.ComputeHash(plumbing.BlobObject, content).String()
}

func (r *Repo) Add(files map[string][]byte, keep map[string]string, v Version) (Version, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.create(); err != nil {
		return v, err
	}
	all := map[string]plumbing.Hash{}
	for name, hash := range keep {
		all[name] = plumbing.NewHash(hash)
	}
	for name, content := range files {
		h, err := r.put(plumbing.BlobObject, func(o plumbing.EncodedObject) error {
			w, err := o.Writer()
			if err != nil {
				return err
			}
			if _, err = w.Write(content); err != nil {
				return err
			}
			return w.Close()
		})
		if err != nil {
			return v, err
		}
		all[name] = h
	}
	tree, err := r.tree(all)
	if err != nil {
		return v, err
	}
	details := v
	details.ID = ""
	b, err := json.Marshal(details)
	if err != nil {
		return v, err
	}
	v.At = v.At.UTC().Truncate(time.Second)
	c := &object.Commit{
		Author:    object.Signature{Name: clean(cmp.Or(v.By, committer)), When: v.At},
		Committer: object.Signature{Name: committer, When: v.At},
		Message:   title(v) + "\n\n" + string(b), TreeHash: tree,
	}
	if len(r.list) > 0 {
		c.ParentHashes = []plumbing.Hash{plumbing.NewHash(r.list[0].ID)}
	}
	h, err := r.put(plumbing.CommitObject, c.Encode)
	if err != nil {
		return v, err
	}
	if err := r.repo.Storer.SetReference(plumbing.NewHashReference(branch, h)); err != nil {
		return v, err
	}
	if err := r.sync(filepath.FromSlash(string(branch))); err != nil {
		return v, err
	}
	v.ID = h.String()
	if v.Items == nil {
		v.Items = []Item{}
	}
	r.list, r.dirty = append([]Version{v}, r.list...), true
	return v, nil
}

func (r *Repo) put(kind plumbing.ObjectType, fill func(plumbing.EncodedObject) error) (plumbing.Hash, error) {
	o := r.repo.Storer.NewEncodedObject()
	o.SetType(kind)
	if err := fill(o); err != nil {
		return plumbing.ZeroHash, err
	}
	if r.repo.Storer.HasEncodedObject(o.Hash()) == nil {
		return o.Hash(), nil
	}
	h, err := r.repo.Storer.SetEncodedObject(o)
	if err != nil {
		return h, err
	}
	return h, r.sync("objects", h.String()[:2], h.String()[2:])
}

func (r *Repo) tree(files map[string]plumbing.Hash) (plumbing.Hash, error) {
	t, dirs := &object.Tree{}, map[string]map[string]plumbing.Hash{}
	for name, h := range files {
		dir, rest, deep := strings.Cut(name, "/")
		if !deep {
			t.Entries = append(t.Entries, object.TreeEntry{Name: name, Mode: filemode.Regular, Hash: h})
			continue
		}
		if dirs[dir] == nil {
			dirs[dir] = map[string]plumbing.Hash{}
		}
		dirs[dir][rest] = h
	}
	for name, inside := range dirs {
		h, err := r.tree(inside)
		if err != nil {
			return h, err
		}
		t.Entries = append(t.Entries, object.TreeEntry{Name: name, Mode: filemode.Dir, Hash: h})
	}
	sort.Sort(object.TreeEntrySorter(t.Entries))
	return r.put(plumbing.TreeObject, t.Encode)
}

func (r *Repo) Tidy() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.open(); err != nil || r.repo == nil || !r.dirty {
		return err
	}
	store, ok := r.repo.Storer.(interface {
		storer.LooseObjectStorer
		storer.PackedObjectStorer
		storer.PackfileWriter
	})
	if !ok {
		return nil
	}
	var loose []plumbing.Hash
	if err := store.ForEachObjectHash(func(h plumbing.Hash) error { loose = append(loose, h); return nil }); err != nil {
		return err
	}
	if len(loose) < maxLoose {
		r.dirty = false
		return nil
	}
	old, err := store.ObjectPacks()
	if err != nil {
		return err
	}
	pack, err := r.pack(store)
	if err != nil {
		return err
	}
	for _, h := range loose {
		if err := store.DeleteLooseObject(h); err != nil {
			return err
		}
	}
	for _, h := range old {
		if h != pack {
			if err := store.DeleteOldObjectPackAndIndex(h, time.Time{}); err != nil {
				return err
			}
		}
	}
	r.repo = nil
	if err := r.open(); err != nil {
		return err
	}
	r.dirty = false
	return nil
}

func (r *Repo) pack(store storer.PackfileWriter) (plumbing.Hash, error) {
	var all []plumbing.Hash
	objects, err := r.repo.Storer.IterEncodedObjects(plumbing.AnyObject)
	if err != nil {
		return plumbing.ZeroHash, err
	}
	if err := objects.ForEach(func(o plumbing.EncodedObject) error { all = append(all, o.Hash()); return nil }); err != nil {
		return plumbing.ZeroHash, err
	}
	w, err := store.PackfileWriter()
	if err != nil {
		return plumbing.ZeroHash, err
	}
	h, err := packfile.NewEncoder(w, r.repo.Storer, false).Encode(all, window)
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	for _, ext := range []string{".pack", ".idx"} {
		if err == nil {
			err = r.sync("objects", "pack", "pack-"+h.String()+ext)
		}
	}
	return h, err
}

func (r *Repo) sync(name ...string) error {
	f, err := os.OpenFile(filepath.Join(append([]string{r.Path}, name...)...), os.O_RDONLY, 0)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

func (r *Repo) Clear() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if filepath.Ext(r.Path) != ".git" {
		return fmt.Errorf("%s is not a versions folder", r.Path)
	}
	r.repo, r.list = nil, nil
	return os.RemoveAll(r.Path)
}

func clean(s string) string {
	return strings.TrimSpace(strings.Map(func(c rune) rune {
		if c < ' ' || c == '<' || c == '>' {
			return ' '
		}
		return c
	}, s))
}

func title(v Version) string {
	switch v.How {
	case First:
		return "First version"
	case Undo:
		return "Last apply undone"
	case Expired:
		return "Last apply undone, because nobody kept it"
	case Restore:
		return "Restored " + v.Of.UTC().Format("2 January 2006, 15:04 UTC")
	}
	var all []string
	for _, i := range v.Items {
		all = append(all, clean(cmp.Or(i.Label, i.Name))+" "+i.Action)
	}
	t := []rune(strings.Join(all, ", "))
	if len(t) > maxTitle {
		t = append(t[:maxTitle], '…')
	}
	return string(t)
}
