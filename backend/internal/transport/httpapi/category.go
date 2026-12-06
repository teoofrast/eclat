package httpapi

import (
	"net/http"

	"eclat/internal/domain"
)

type categoryDTO struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func toCategoryDTO(c *domain.Category) categoryDTO {
	return categoryDTO{ID: c.ID, Name: c.Name}
}

func (s *Server) listCategories(w http.ResponseWriter, r *http.Request) {
	categories, err := s.categories.List(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := make([]categoryDTO, len(categories))
	for i := range categories {
		out[i] = toCategoryDTO(&categories[i])
	}
	writeJSON(w, http.StatusOK, out)
}

type categoryInput struct {
	Name string `json:"name"`
}

func (s *Server) createCategory(w http.ResponseWriter, r *http.Request, _ *domain.User) {
	var in categoryInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	c, err := s.categories.Create(r.Context(), in.Name)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toCategoryDTO(c))
}

func (s *Server) renameCategory(w http.ResponseWriter, r *http.Request, _ *domain.User) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in categoryInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	c, err := s.categories.Rename(r.Context(), id, in.Name)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toCategoryDTO(c))
}

// deleteCategory удаляет категорию; её товары остаются в каталоге без категории.
func (s *Server) deleteCategory(w http.ResponseWriter, r *http.Request, _ *domain.User) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.categories.Delete(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
