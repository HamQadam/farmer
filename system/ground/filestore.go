// File: system/ground/filestore.go
package ground

import (
	"encoding/json"
	"farmer/internal/utils"
	"farmer/system/ground/models"
	"farmer/system/storage"
	"strings"
)

// groundCollection is empty because the underlying DataStore is already
// initialized with the 'grounds' directory as its base path.
const groundCollection = ""

// FileGroundStore implements ground.Store
type FileGroundStore struct {
	dataStore storage.DataStore
}

func NewFileGroundStore(ds storage.DataStore) *FileGroundStore {
	return &FileGroundStore{dataStore: ds}
}

func groundKey(name string) string {
	return utils.SanitizeFilename(name) + ".json"
}

func (s *FileGroundStore) CreateGround(g *models.Ground) error {
	return s.save(g)
}

func (s *FileGroundStore) UpdateGround(g *models.Ground) error {
	return s.save(g)
}

func (s *FileGroundStore) save(g *models.Ground) error {
	key := groundKey(g.Name)
	data, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return err
	}
	return s.dataStore.Set(groundCollection, key, data)
}

func (s *FileGroundStore) GetGroundByName(name string) (*models.Ground, error) {
	key := groundKey(name)
	data, err := s.dataStore.Get(groundCollection, key)
	if err != nil {
		if err == storage.ErrKeyNotFound || err == storage.ErrCollectionNotFound {
			return nil, ErrGroundNotFound
		}
		return nil, err
	}
	var g models.Ground
	if err := json.Unmarshal(data, &g); err != nil {
		return nil, err
	}
	return &g, nil
}

func (s *FileGroundStore) GetGroundByID(id string) (*models.Ground, error) {
	all, err := s.ListGrounds()
	if err != nil {
		return nil, err
	}
	for _, g := range all {
		if g.ID == id {
			return g, nil
		}
	}
	return nil, ErrGroundNotFound
}

func (s *FileGroundStore) DeleteGround(id string) error {
	g, err := s.GetGroundByID(id)
	if err != nil {
		return err
	}

	key := groundKey(g.Name)
	return s.dataStore.Delete(groundCollection, key)
}

func (s *FileGroundStore) ListGrounds() ([]*models.Ground, error) {
	keys, err := s.dataStore.List(groundCollection, "")
	if err != nil {
		if err == storage.ErrCollectionNotFound {
			return []*models.Ground{}, nil
		}
		return nil, err
	}
	var list []*models.Ground
	for _, key := range keys {
		if !strings.HasSuffix(key, ".json") {
			continue
		}
		data, err := s.dataStore.Get(groundCollection, key)
		if err == nil {
			var g models.Ground
			if json.Unmarshal(data, &g) == nil {
				list = append(list, &g)
			}
		}
	}
	return list, nil
}
