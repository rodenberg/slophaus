// Package tabs keeps the open repository tabs, their order, the active one
// and each tab's view state, restored on launch (F-TABS).
package tabs

import (
	"database/sql"
	"fmt"

	"slophaus/src/domain"
)

// Service stores the tabs.
type Service struct {
	database *sql.DB
}

// NewService returns the tabs service.
func NewService(connection *sql.DB) *Service {
	return &Service{database: connection}
}

// List returns the open tabs in order.
func (service *Service) List() ([]domain.Tab, error) {
	rows, err := service.database.Query(`SELECT repository_id, position, active, view_state FROM tabs ORDER BY position`)
	if err != nil {
		return nil, fmt.Errorf("listing tabs: %w", err)
	}
	defer rows.Close()
	tabs := []domain.Tab{}
	for rows.Next() {
		var tab domain.Tab
		if err := rows.Scan(&tab.RepositoryID, &tab.Position, &tab.Active, &tab.ViewState); err != nil {
			return nil, err
		}
		tabs = append(tabs, tab)
	}
	return tabs, rows.Err()
}

// OpenRepositoryIDs returns the repositories open in tabs.
func (service *Service) OpenRepositoryIDs() []string {
	tabs, err := service.List()
	if err != nil {
		return nil
	}
	identifiers := make([]string, 0, len(tabs))
	for _, tab := range tabs {
		identifiers = append(identifiers, tab.RepositoryID)
	}
	return identifiers
}

// Open adds a tab at the end, or keeps an open one, and makes it active.
func (service *Service) Open(repositoryID string) error {
	_, err := service.database.Exec(`INSERT INTO tabs (repository_id, position) VALUES (?, (SELECT COALESCE(MAX(position), -1) + 1 FROM tabs))
		ON CONFLICT (repository_id) DO NOTHING`, repositoryID)
	if err != nil {
		return err
	}
	return service.Activate(repositoryID)
}

// Close closes a tab.
func (service *Service) Close(repositoryID string) error {
	_, err := service.database.Exec(`DELETE FROM tabs WHERE repository_id = ?`, repositoryID)
	return err
}

// Activate makes a tab the active one; an empty identifier activates the
// Repositories tab.
func (service *Service) Activate(repositoryID string) error {
	_, err := service.database.Exec(`UPDATE tabs SET active = (repository_id = ?)`, repositoryID)
	return err
}

// Reorder sets the order of the tabs.
func (service *Service) Reorder(repositoryIDs []string) error {
	transaction, err := service.database.Begin()
	if err != nil {
		return err
	}
	defer transaction.Rollback()
	for position, id := range repositoryIDs {
		if _, err := transaction.Exec(`UPDATE tabs SET position = ? WHERE repository_id = ?`, position, id); err != nil {
			return err
		}
	}
	return transaction.Commit()
}

// SaveViewState keeps a tab's view, selection and filters as JSON.
func (service *Service) SaveViewState(repositoryID string, viewState string) error {
	_, err := service.database.Exec(`UPDATE tabs SET view_state = ? WHERE repository_id = ?`, viewState, repositoryID)
	return err
}
