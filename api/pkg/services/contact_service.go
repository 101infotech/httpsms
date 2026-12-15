package services

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/repositories"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/NdoleStudio/stacktrace"
	"github.com/dgraph-io/ristretto/v2"
	"github.com/google/uuid"
)

// contactMapCacheTTL bounds cross-instance staleness because invalidation is process-local.
const (
	contactMapCacheTTL               = 5 * time.Minute
	contactGenerationCleanupInterval = time.Hour
)

// ContactCacheEntry stores a contact together with its user's cache generation.
type ContactCacheEntry struct {
	contact    *entities.Contact
	generation uint64
}

type contactGeneration struct {
	value      uint64
	lastAccess time.Time
}

// ContactService owns contact CRUD and phone-number contact lookups.
type ContactService struct {
	service
	logger                telemetry.Logger
	tracer                telemetry.Tracer
	repository            repositories.ContactRepository
	cache                 *ristretto.Cache[string, ContactCacheEntry]
	generationMu          sync.Mutex
	generations           map[entities.UserID]contactGeneration
	nextGeneration        uint64
	lastGenerationCleanup time.Time
}

// NewContactService creates a new ContactService.
func NewContactService(
	logger telemetry.Logger,
	tracer telemetry.Tracer,
	repository repositories.ContactRepository,
	contactCache *ristretto.Cache[string, ContactCacheEntry],
) (s *ContactService) {
	return &ContactService{
		logger:      logger.WithService(fmt.Sprintf("%T", s)),
		tracer:      tracer,
		repository:  repository,
		cache:       contactCache,
		generations: make(map[entities.UserID]contactGeneration),
	}
}

func (service *ContactService) cacheKey(userID entities.UserID, phoneNumber string) string {
	return fmt.Sprintf("%s|%s", userID, phoneNumber)
}

func (service *ContactService) generation(userID entities.UserID) uint64 {
	now := time.Now()
	service.generationMu.Lock()
	defer service.generationMu.Unlock()

	service.expireGenerationsLocked(now)
	if generation, ok := service.generations[userID]; ok {
		generation.lastAccess = now
		service.generations[userID] = generation
		return generation.value
	}

	service.nextGeneration++
	service.generations[userID] = contactGeneration{
		value:      service.nextGeneration,
		lastAccess: now,
	}
	return service.nextGeneration
}

func (service *ContactService) advanceGeneration(userID entities.UserID) {
	now := time.Now()
	service.generationMu.Lock()
	defer service.generationMu.Unlock()

	service.expireGenerationsLocked(now)
	service.nextGeneration++
	service.generations[userID] = contactGeneration{
		value:      service.nextGeneration,
		lastAccess: now,
	}
}

func (service *ContactService) expireGenerations(now time.Time) {
	service.generationMu.Lock()
	defer service.generationMu.Unlock()
	service.expireGenerationsLocked(now)
}

func (service *ContactService) expireGenerationsLocked(now time.Time) {
	if !service.lastGenerationCleanup.IsZero() &&
		now.Sub(service.lastGenerationCleanup) < contactGenerationCleanupInterval {
		return
	}
	for userID, generation := range service.generations {
		if now.Sub(generation.lastAccess) >= contactMapCacheTTL {
			delete(service.generations, userID)
		}
	}
	service.lastGenerationCleanup = now
}

// CreateMany persists one or many contacts in a single batch.
func (service *ContactService) CreateMany(ctx context.Context, userID entities.UserID, contacts []*entities.Contact) error {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	for _, contact := range contacts {
		contact.Groups = entities.SanitizeContactGroups(contact.Groups)
	}

	if err := service.repository.Store(ctx, contacts); err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot store [%d] contacts for user [%s]", len(contacts), userID))
	}

	phoneNumbers := make([]string, 0)
	for _, contact := range contacts {
		phoneNumbers = append(phoneNumbers, contact.PhoneNumbers...)
	}
	service.invalidate(userID, phoneNumbers)
	return nil
}

// ContactImport is the result of matching imported records against existing
// contacts by phone number: Create holds new contacts, Update holds existing
// contacts that already have the imported values merged in.
type ContactImport struct {
	Create []*entities.Contact
	Update []*entities.Contact
}

// PrepareImport matches imported records to existing contacts by any shared
// phone number, merging duplicates inside the import too. Nothing is saved
// until CommitImport, so callers can check entitlements for len(Create) first.
func (service *ContactService) PrepareImport(ctx context.Context, userID entities.UserID, imported []*entities.Contact) (*ContactImport, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	phoneNumbers := make([]string, 0, len(imported))
	for _, contact := range imported {
		phoneNumbers = append(phoneNumbers, contact.PhoneNumbers...)
	}

	byPhone := make(map[string]*entities.Contact, len(phoneNumbers))
	isExisting := make(map[*entities.Contact]bool)
	if len(phoneNumbers) > 0 {
		existing, err := service.repository.FetchByPhoneNumbers(ctx, userID, phoneNumbers)
		if err != nil {
			return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot fetch existing contacts for import for user [%s]", userID))
		}
		// FetchByPhoneNumbers orders by updated_at ascending, so the most
		// recently updated contact wins when two share a number.
		for index := range *existing {
			contact := &(*existing)[index]
			isExisting[contact] = true
			for _, number := range contact.PhoneNumbers {
				byPhone[number] = contact
			}
		}
	}

	result := &ContactImport{}
	queued := make(map[*entities.Contact]bool)
	for _, contact := range imported {
		var target *entities.Contact
		for _, number := range contact.PhoneNumbers {
			if match, found := byPhone[number]; found {
				target = match
				break
			}
		}
		if target == nil {
			target = contact
			result.Create = append(result.Create, contact)
			queued[contact] = true
		} else {
			target.MergeImport(contact)
			if isExisting[target] && !queued[target] {
				result.Update = append(result.Update, target)
				queued[target] = true
			}
		}
		for _, number := range target.PhoneNumbers {
			byPhone[number] = target
		}
	}

	return result, nil
}

// CommitImport saves a prepared import.
func (service *ContactService) CommitImport(ctx context.Context, userID entities.UserID, result *ContactImport) error {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	if err := service.CreateMany(ctx, userID, result.Create); err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot create [%d] imported contacts for user [%s]", len(result.Create), userID))
	}

	if err := service.repository.UpdateMany(ctx, result.Update); err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot update [%d] imported contacts for user [%s]", len(result.Update), userID))
	}

	phoneNumbers := make([]string, 0)
	for _, contact := range result.Update {
		phoneNumbers = append(phoneNumbers, contact.PhoneNumbers...)
	}
	service.invalidate(userID, phoneNumbers)
	return nil
}

// Facets returns the values contacts can be filtered by, with counts.
func (service *ContactService) Facets(ctx context.Context, userID entities.UserID) (*entities.ContactFacets, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	facets, err := service.repository.Facets(ctx, userID)
	if err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot load contact facets for user [%s]", userID))
	}
	return facets, nil
}

// Get returns a single contact scoped to the user.
func (service *ContactService) Get(ctx context.Context, userID entities.UserID, contactID uuid.UUID) (*entities.Contact, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	contact, err := service.repository.Load(ctx, userID, contactID)
	if err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.PropagateWithCodef(err, stacktrace.GetCode(err), "cannot load contact [%s] for user [%s]", contactID, userID))
	}
	return contact, nil
}

// Index lists contacts for a user with the provided search/pagination params.
func (service *ContactService) Index(ctx context.Context, userID entities.UserID, params repositories.IndexParams) (*[]entities.Contact, error) {
	ctx, span, ctxLogger := service.tracer.StartWithLogger(ctx, service.logger)
	defer span.End()

	contacts, err := service.repository.Index(ctx, userID, params)
	if err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot index contacts for user [%s]", userID))
	}

	ctxLogger.Info(fmt.Sprintf("fetched [%d] contacts with params [%+#v]", len(*contacts), params))
	return contacts, nil
}

// Count returns the total number of contacts for a user matching the same
// search filter as Index, ignoring pagination. It lets callers report an
// accurate total independent of the current page's skip/limit.
func (service *ContactService) Count(ctx context.Context, userID entities.UserID, params repositories.IndexParams) (int64, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	total, err := service.repository.Count(ctx, userID, params)
	if err != nil {
		return 0, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot count contacts for user [%s]", userID))
	}
	return total, nil
}

// Groups lists the group labels for a user with their contact counts.
func (service *ContactService) Groups(ctx context.Context, userID entities.UserID) ([]entities.ContactGroup, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	groups, err := service.repository.Groups(ctx, userID)
	if err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot list contact groups for user [%s]", userID))
	}
	return groups, nil
}

// RenameGroup renames a group label on all the user's contacts.
func (service *ContactService) RenameGroup(ctx context.Context, userID entities.UserID, oldName string, newName string) error {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	if err := service.repository.RenameGroup(ctx, userID, oldName, newName); err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot rename contact group [%s] for user [%s]", oldName, userID))
	}

	service.invalidate(userID, nil)
	return nil
}

// DeleteGroup removes a group label from all the user's contacts while keeping
// the contacts themselves.
func (service *ContactService) DeleteGroup(ctx context.Context, userID entities.UserID, name string) error {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	if err := service.repository.DeleteGroup(ctx, userID, name); err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot delete contact group [%s] for user [%s]", name, userID))
	}

	service.invalidate(userID, nil)
	return nil
}

// Update persists changes to a contact and invalidates its old and new numbers.
func (service *ContactService) Update(ctx context.Context, contact *entities.Contact, previousPhoneNumbers []string) error {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	contact.Groups = entities.SanitizeContactGroups(contact.Groups)

	if err := service.repository.Update(ctx, contact); err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot update contact [%s] for user [%s]", contact.ID, contact.UserID))
	}

	phoneNumbers := make([]string, 0, len(previousPhoneNumbers)+len(contact.PhoneNumbers))
	phoneNumbers = append(phoneNumbers, previousPhoneNumbers...)
	phoneNumbers = append(phoneNumbers, contact.PhoneNumbers...)
	service.invalidate(contact.UserID, phoneNumbers)
	return nil
}

// Delete removes a contact scoped to the user and invalidates its phone numbers.
func (service *ContactService) Delete(ctx context.Context, userID entities.UserID, contactID uuid.UUID) error {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	contact, err := service.repository.Load(ctx, userID, contactID)
	if err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.PropagateWithCodef(err, stacktrace.GetCode(err), "cannot load contact [%s] for user [%s] before delete", contactID, userID))
	}

	if err := service.repository.Delete(ctx, userID, contactID); err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot delete contact [%s] for user [%s]", contactID, userID))
	}

	service.invalidate(userID, contact.PhoneNumbers)
	return nil
}

// DeleteAllForUser removes every contact owned by a user and clears cached contacts.
func (service *ContactService) DeleteAllForUser(ctx context.Context, userID entities.UserID) error {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	if err := service.repository.DeleteAllForUser(ctx, userID); err != nil {
		return service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot delete all contacts for user [%s]", userID))
	}

	service.invalidate(userID, nil)
	return nil
}

// GetContactMap resolves only the requested phone numbers. Each contact is
// cached independently by user and phone number.
func (service *ContactService) GetContactMap(ctx context.Context, userID entities.UserID, phoneNumbers []string) (map[string]*entities.Contact, error) {
	ctx, span, ctxLogger := service.tracer.StartWithLogger(ctx, service.logger)
	defer span.End()

	generation := service.generation(userID)
	result := make(map[string]*entities.Contact, len(phoneNumbers))
	missing := make([]string, 0, len(phoneNumbers))
	missingSet := make(map[string]struct{}, len(phoneNumbers))
	requested := make(map[string]struct{}, len(phoneNumbers))
	for _, phoneNumber := range phoneNumbers {
		if _, seen := requested[phoneNumber]; seen {
			continue
		}
		requested[phoneNumber] = struct{}{}
		key := service.cacheKey(userID, phoneNumber)
		if entry, found := service.cache.Get(key); found {
			if entry.generation == generation {
				if entry.contact != nil {
					result[phoneNumber] = entry.contact
				}
				continue
			}
			service.cache.Del(key)
		}
		missing = append(missing, phoneNumber)
		missingSet[phoneNumber] = struct{}{}
	}

	if len(missing) == 0 {
		return result, nil
	}

	ctxLogger.Info(fmt.Sprintf("fetching [%d] missing contacts by phone numbers for user [%s]", len(missing), userID))
	contacts, err := service.repository.FetchByPhoneNumbers(ctx, userID, missing)
	if err != nil {
		return nil, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot fetch contacts by phone numbers for user [%s]", userID))
	}

	for index := range *contacts {
		contact := (*contacts)[index]
		for _, phoneNumber := range contact.PhoneNumbers {
			if _, requested := missingSet[phoneNumber]; requested {
				result[phoneNumber] = &contact
			}
		}
	}

	if service.generation(userID) == generation {
		for _, phoneNumber := range missing {
			contact := result[phoneNumber]
			entry := ContactCacheEntry{contact: contact, generation: generation}
			if accepted := service.cache.SetWithTTL(service.cacheKey(userID, phoneNumber), entry, 1, contactMapCacheTTL); !accepted {
				ctxLogger.Error(stacktrace.NewErrorf("cannot cache contact lookup for user [%s] and phone number [%s]", userID, phoneNumber))
			}
		}
	}

	return result, nil
}

func (service *ContactService) invalidate(userID entities.UserID, phoneNumbers []string) {
	service.advanceGeneration(userID)
	service.cache.Wait()
	for _, phoneNumber := range phoneNumbers {
		service.cache.Del(service.cacheKey(userID, phoneNumber))
	}
}

// OptOutByReply marks every contact with the phone number as opted out after
// they replied with a stop keyword. A number that is not a contact yet is
// saved as one, so later sends to it are left out too. It returns how many
// contacts changed.
func (service *ContactService) OptOutByReply(ctx context.Context, userID entities.UserID, phoneNumber string, reply string) (int, error) {
	ctx, span := service.tracer.Start(ctx)
	defer span.End()

	now := time.Now().UTC()
	reason := fmt.Sprintf("replied %q", truncateRunes(reply, 60))

	contacts, err := service.repository.FetchByPhoneNumbers(ctx, userID, []string{phoneNumber})
	if err != nil {
		return 0, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot fetch contacts of [%s] for user [%s]", phoneNumber, userID))
	}

	if len(*contacts) == 0 {
		contact := &entities.Contact{
			ID:           uuid.New(),
			UserID:       userID,
			Name:         phoneNumber,
			PhoneNumbers: []string{phoneNumber},
			Stage:        entities.ContactStageNew,
			Properties:   entities.ContactProperties{},
			OptedOutAt:   &now,
			OptOutReason: reason,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		if err = service.CreateMany(ctx, userID, []*entities.Contact{contact}); err != nil {
			return 0, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot save opted out number for user [%s]", userID))
		}
		return 1, nil
	}

	changed := 0
	for index := range *contacts {
		contact := &(*contacts)[index]
		if contact.OptedOutAt != nil {
			continue
		}
		contact.OptedOutAt = &now
		contact.OptOutReason = reason
		contact.UpdatedAt = now
		if err = service.Update(ctx, contact, contact.PhoneNumbers); err != nil {
			return changed, service.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot opt out contact [%s]", contact.ID))
		}
		changed++
	}
	return changed, nil
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}
