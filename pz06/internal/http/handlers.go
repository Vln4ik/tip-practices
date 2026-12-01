package httpapi

import (
	"errors"
	"net/http"
	"net/mail"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Vln4ik/tip-practices/pz06/internal/models"
	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type handlers struct{ db *gorm.DB }

func (h *handlers) createUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	u := models.User{Name: strings.TrimSpace(in.Name), Email: strings.TrimSpace(in.Email)}
	addr, err := mail.ParseAddress(u.Email)
	if u.Name == "" || utf8.RuneCountInString(u.Name) > 100 || err != nil || addr.Address != u.Email || utf8.RuneCountInString(u.Email) > 200 {
		writeError(w, http.StatusBadRequest, "provide a name up to 100 characters and an email up to 200 characters")
		return
	}
	err = h.db.WithContext(r.Context()).Create(&u).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		writeError(w, http.StatusConflict, "email already exists")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create user")
		return
	}
	writeJSON(w, http.StatusCreated, u)
}

type noteInput struct {
	Title   string   `json:"title"`
	Content string   `json:"content"`
	UserID  uint     `json:"userId"`
	Tags    []string `json:"tags"`
}

// Normalize once and acquire potentially shared tag rows in a consistent order.
func tagNames(values []string) ([]string, error) {
	seen := make(map[string]bool, len(values))
	var names []string
	for _, value := range values {
		name := strings.TrimSpace(value)
		if utf8.RuneCountInString(name) > 50 {
			return nil, errors.New("tag exceeds 50 characters")
		}
		if name != "" && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names, nil
}

func resolveTags(tx *gorm.DB, names []string) ([]models.Tag, error) {
	if len(names) == 0 {
		return []models.Tag{}, nil
	}
	candidates := make([]models.Tag, len(names))
	for i, name := range names {
		candidates[i].Name = name
	}
	conflict := clause.OnConflict{Columns: []clause.Column{{Name: "name"}}, DoNothing: true}
	if err := tx.Clauses(conflict).Create(&candidates).Error; err != nil {
		return nil, err
	}
	// A conflicting INSERT returns no ID. Read every persisted row by name.
	var tags []models.Tag
	err := tx.Where("name IN ?", names).Order("name ASC").Find(&tags).Error
	return tags, err
}

func loadNote(d *gorm.DB, id uint) (models.Note, error) {
	var note models.Note
	err := d.Preload("User").Preload("Tags", func(q *gorm.DB) *gorm.DB {
		return q.Order("name ASC")
	}).First(&note, id).Error
	return note, err
}

func (h *handlers) createNote(w http.ResponseWriter, r *http.Request) {
	var in noteInput
	if !readJSON(w, r, &in) {
		return
	}
	title := strings.TrimSpace(in.Title)
	if title == "" || utf8.RuneCountInString(title) > 200 || in.UserID == 0 || uint64(in.UserID) > 1<<63-1 {
		writeError(w, http.StatusBadRequest, "provide a positive userId and a title of 1 to 200 characters")
		return
	}
	names, err := tagNames(in.Tags)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var result models.Note
	err = h.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		tags, err := resolveTags(tx, names)
		if err != nil {
			return err
		}
		note := models.Note{Title: title, Content: in.Content, UserID: in.UserID, Tags: tags}
		// Tags already exist. GORM inserts the note and the note_tags links.
		if err := tx.Omit("Tags.*").Create(&note).Error; err != nil {
			return err
		}
		result, err = loadNote(tx, note.ID)
		return err
	})
	if errors.Is(err, gorm.ErrForeignKeyViolated) {
		writeError(w, http.StatusBadRequest, "unknown userId")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create note")
		return
	}
	w.Header().Set("Location", "/notes/"+strconv.FormatUint(uint64(result.ID), 10))
	writeJSON(w, http.StatusCreated, result)
}

func (h *handlers) getNote(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseUint(chi.URLParam(r, "id"), 10, 63)
	if err != nil || id == 0 || uint64(uint(id)) != id {
		writeError(w, http.StatusBadRequest, "invalid note id")
		return
	}
	note, err := loadNote(h.db.WithContext(r.Context()), uint(id))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		writeError(w, http.StatusNotFound, "note not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read note")
		return
	}
	writeJSON(w, http.StatusOK, note)
}
