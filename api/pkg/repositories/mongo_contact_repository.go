package repositories

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/NdoleStudio/stacktrace"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// mongoContactRepository is responsible for persisting entities.Contact in MongoDB.
type mongoContactRepository struct {
	logger     telemetry.Logger
	tracer     telemetry.Tracer
	collection *mongo.Collection
}

// NewMongoContactRepository creates the MongoDB version of the ContactRepository.
func NewMongoContactRepository(
	logger telemetry.Logger,
	tracer telemetry.Tracer,
	db *mongo.Database,
) ContactRepository {
	return &mongoContactRepository{
		logger:     logger.WithService(fmt.Sprintf("%T", &mongoContactRepository{})),
		tracer:     tracer,
		collection: db.Collection(collectionContacts),
	}
}

func (repository *mongoContactRepository) Store(ctx context.Context, contacts []*entities.Contact) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	if len(contacts) == 0 {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, dbOperationDuration)
	defer cancel()

	documents := make([]any, len(contacts))
	for index, contact := range contacts {
		documents[index] = contact
	}

	if _, err := repository.collection.InsertMany(ctx, documents); err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot store [%d] contacts", len(contacts)))
	}

	return nil
}

func (repository *mongoContactRepository) Update(ctx context.Context, contact *entities.Contact) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	ctx, cancel := context.WithTimeout(ctx, dbOperationDuration)
	defer cancel()

	filter := mongoContactIDFilter(contact.UserID, contact.ID)
	if _, err := repository.collection.ReplaceOne(ctx, filter, contact); err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot update contact with ID [%s]", contact.ID))
	}

	return nil
}

func (repository *mongoContactRepository) UpdateMany(ctx context.Context, contacts []*entities.Contact) error {
	for _, contact := range contacts {
		if err := repository.Update(ctx, contact); err != nil {
			return stacktrace.Propagatef(err, "cannot update [%d] contacts", len(contacts))
		}
	}
	return nil
}

func (repository *mongoContactRepository) Facets(ctx context.Context, userID entities.UserID) (*entities.ContactFacets, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	ctx, cancel := context.WithTimeout(ctx, dbOperationDuration)
	defer cancel()

	match := bson.D{{Key: "$match", Value: bson.D{{Key: "user_id", Value: string(userID)}}}}
	count := func(field string, unwind bool) ([]entities.ContactFacet, error) {
		pipeline := mongo.Pipeline{match}
		if unwind {
			pipeline = append(pipeline, bson.D{{Key: "$unwind", Value: "$" + field}})
		}
		pipeline = append(pipeline,
			bson.D{{Key: "$group", Value: bson.D{
				{Key: "_id", Value: bson.D{{Key: "$ifNull", Value: bson.A{"$" + field, ""}}}},
				{Key: "count", Value: bson.D{{Key: "$sum", Value: 1}}},
			}}},
			bson.D{{Key: "$sort", Value: bson.D{{Key: "count", Value: -1}, {Key: "_id", Value: 1}}}},
			bson.D{{Key: "$project", Value: bson.D{{Key: "_id", Value: 0}, {Key: "value", Value: "$_id"}, {Key: "count", Value: 1}}}},
		)
		cursor, err := repository.collection.Aggregate(ctx, pipeline)
		if err != nil {
			return nil, err
		}
		defer cursor.Close(ctx)
		result := make([]entities.ContactFacet, 0)
		err = cursor.All(ctx, &result)
		return result, err
	}

	facets := &entities.ContactFacets{}
	var err error
	if facets.Brands, err = count("brands", true); err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot count contact brands for user [%s]", userID))
	}
	if facets.Interests, err = count("interests", true); err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot count contact interests for user [%s]", userID))
	}
	if facets.Stages, err = count("stage", false); err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot count contact stages for user [%s]", userID))
	}
	if facets.Areas, err = count("area", false); err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot count contact areas for user [%s]", userID))
	}
	if facets.Total, err = repository.collection.CountDocuments(ctx, bson.D{{Key: "user_id", Value: string(userID)}}); err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot count contacts for user [%s]", userID))
	}
	if facets.OptedOut, err = repository.collection.CountDocuments(ctx, mongoContactFilter(userID, IndexParams{Contact: entities.ContactFilter{Consent: entities.ContactConsentOptedOut}})); err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot count opted out contacts for user [%s]", userID))
	}

	return facets, nil
}

func (repository *mongoContactRepository) Load(ctx context.Context, userID entities.UserID, contactID uuid.UUID) (*entities.Contact, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	ctx, cancel := context.WithTimeout(ctx, dbOperationDuration)
	defer cancel()

	contact := new(entities.Contact)
	err := repository.collection.FindOne(ctx, mongoContactIDFilter(userID, contactID)).Decode(contact)
	if err == mongo.ErrNoDocuments {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.PropagateWithCodef(err, ErrCodeNotFound, "contact with ID [%s] for user [%s] does not exist", contactID, userID))
	}
	if err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot load contact with ID [%s] for user [%s]", contactID, userID))
	}

	return contact, nil
}

func (repository *mongoContactRepository) Index(ctx context.Context, userID entities.UserID, params IndexParams) (*[]entities.Contact, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	ctx, cancel := context.WithTimeout(ctx, dbOperationDuration)
	defer cancel()

	findOptions := options.Find().
		SetSort(mongoContactSort(params)).
		SetSkip(int64(params.Skip)).
		SetLimit(int64(params.Limit))
	cursor, err := repository.collection.Find(ctx, mongoContactFilter(userID, params), findOptions)
	if err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot index contacts for user [%s] with params [%+#v]", userID, params))
	}
	defer cursor.Close(ctx)

	contacts := make([]entities.Contact, 0)
	if err = cursor.All(ctx, &contacts); err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot decode contacts for user [%s]", userID))
	}

	return &contacts, nil
}

func (repository *mongoContactRepository) Count(ctx context.Context, userID entities.UserID, params IndexParams) (int64, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	ctx, cancel := context.WithTimeout(ctx, dbOperationDuration)
	defer cancel()

	count, err := repository.collection.CountDocuments(ctx, mongoContactFilter(userID, params))
	if err != nil {
		return 0, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot count contacts for user [%s] with query [%s]", userID, params.Query))
	}

	return count, nil
}

func (repository *mongoContactRepository) Groups(ctx context.Context, userID entities.UserID) ([]entities.ContactGroup, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	ctx, cancel := context.WithTimeout(ctx, dbOperationDuration)
	defer cancel()

	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.D{{Key: "user_id", Value: string(userID)}}}},
		{{Key: "$unwind", Value: "$groups"}},
		{{Key: "$group", Value: bson.D{
			{Key: "_id", Value: "$groups"},
			{Key: "count", Value: bson.D{{Key: "$sum", Value: 1}}},
		}}},
		{{Key: "$sort", Value: bson.D{{Key: "_id", Value: 1}}}},
		{{Key: "$project", Value: bson.D{
			{Key: "_id", Value: 0},
			{Key: "name", Value: "$_id"},
			{Key: "count", Value: 1},
		}}},
	}

	cursor, err := repository.collection.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot list contact groups for user [%s]", userID))
	}
	defer cursor.Close(ctx)

	groups := make([]entities.ContactGroup, 0)
	if err = cursor.All(ctx, &groups); err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot decode contact groups for user [%s]", userID))
	}

	return groups, nil
}

func (repository *mongoContactRepository) RenameGroup(ctx context.Context, userID entities.UserID, oldName string, newName string) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	ctx, cancel := context.WithTimeout(ctx, dbOperationDuration)
	defer cancel()

	filter := bson.D{
		{Key: "user_id", Value: string(userID)},
		{Key: "groups", Value: oldName},
	}
	// Drop the old label and any case-insensitive duplicate of the target
	// label, then append the new label in a single atomic update.
	update := mongo.Pipeline{
		{{Key: "$set", Value: bson.D{{Key: "groups", Value: bson.D{
			{Key: "$concatArrays", Value: bson.A{
				bson.D{{Key: "$filter", Value: bson.D{
					{Key: "input", Value: "$groups"},
					{Key: "as", Value: "group"},
					{Key: "cond", Value: bson.D{{Key: "$and", Value: bson.A{
						bson.D{{Key: "$ne", Value: bson.A{
							bson.D{{Key: "$toLower", Value: "$$group"}},
							strings.ToLower(oldName),
						}}},
						bson.D{{Key: "$ne", Value: bson.A{
							bson.D{{Key: "$toLower", Value: "$$group"}},
							strings.ToLower(newName),
						}}},
					}}}},
				}}},
				bson.A{newName},
			}},
		}}}}},
	}

	if _, err := repository.collection.UpdateMany(ctx, filter, update); err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot rename contact group [%s] to [%s] for user [%s]", oldName, newName, userID))
	}

	return nil
}

func (repository *mongoContactRepository) DeleteGroup(ctx context.Context, userID entities.UserID, name string) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	ctx, cancel := context.WithTimeout(ctx, dbOperationDuration)
	defer cancel()

	filter := bson.D{
		{Key: "user_id", Value: string(userID)},
		{Key: "groups", Value: name},
	}
	update := bson.D{{Key: "$pull", Value: bson.D{{Key: "groups", Value: name}}}}

	if _, err := repository.collection.UpdateMany(ctx, filter, update); err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot delete contact group [%s] for user [%s]", name, userID))
	}

	return nil
}

func (repository *mongoContactRepository) FetchByPhoneNumbers(ctx context.Context, userID entities.UserID, phoneNumbers []string) (*[]entities.Contact, error) {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	ctx, cancel := context.WithTimeout(ctx, dbOperationDuration)
	defer cancel()

	findOptions := options.Find().SetSort(bson.D{
		{Key: "updated_at", Value: 1},
		{Key: "_id", Value: 1},
	})
	cursor, err := repository.collection.Find(ctx, mongoContactPhoneNumbersFilter(userID, phoneNumbers), findOptions)
	if err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot fetch contacts for user [%s] by phone numbers [%v]", userID, phoneNumbers))
	}
	defer cursor.Close(ctx)

	contacts := make([]entities.Contact, 0)
	if err = cursor.All(ctx, &contacts); err != nil {
		return nil, repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot decode contacts for user [%s] by phone numbers", userID))
	}

	return &contacts, nil
}

func (repository *mongoContactRepository) Delete(ctx context.Context, userID entities.UserID, contactID uuid.UUID) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	ctx, cancel := context.WithTimeout(ctx, dbOperationDuration)
	defer cancel()

	if _, err := repository.collection.DeleteOne(ctx, mongoContactIDFilter(userID, contactID)); err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot delete contact with ID [%s] for user [%s]", contactID, userID))
	}

	return nil
}

func (repository *mongoContactRepository) DeleteAllForUser(ctx context.Context, userID entities.UserID) error {
	ctx, span := repository.tracer.Start(ctx)
	defer span.End()

	ctx, cancel := context.WithTimeout(ctx, dbOperationDuration)
	defer cancel()

	if _, err := repository.collection.DeleteMany(ctx, bson.D{{Key: "user_id", Value: string(userID)}}); err != nil {
		return repository.tracer.WrapErrorSpan(span, stacktrace.Propagatef(err, "cannot delete all contacts for user [%s]", userID))
	}

	return nil
}

func mongoContactFilter(userID entities.UserID, params IndexParams) bson.D {
	query, group := params.Query, params.Group
	filter := bson.D{{Key: "user_id", Value: string(userID)}}
	if group != "" {
		filter = append(filter, bson.E{Key: "groups", Value: group})
	}
	filter = appendMongoContactFilter(filter, params.Contact)
	if params.Segment != nil {
		filter = append(filter, bson.E{Key: "$and", Value: bson.A{appendMongoContactFilter(bson.D{}, *params.Segment)}})
	}
	if query == "" {
		return filter
	}

	expression := bson.Regex{Pattern: regexp.QuoteMeta(query), Options: "i"}
	return append(filter, bson.E{Key: "$or", Value: bson.A{
		bson.D{{Key: "name", Value: expression}},
		bson.D{{Key: "business_name", Value: expression}},
		bson.D{{Key: "emails", Value: expression}},
		bson.D{{Key: "phone_numbers", Value: expression}},
	}})
}

func appendMongoContactFilter(filter bson.D, contactFilter entities.ContactFilter) bson.D {
	in := func(values []string) bson.D { return bson.D{{Key: "$in", Value: values}} }
	if len(contactFilter.Brands) > 0 {
		filter = append(filter, bson.E{Key: "brands", Value: in(contactFilter.Brands)})
	}
	if len(contactFilter.Interests) > 0 {
		filter = append(filter, bson.E{Key: "interests", Value: in(contactFilter.Interests)})
	}
	if len(contactFilter.Groups) > 0 {
		filter = append(filter, bson.E{Key: "groups", Value: in(contactFilter.Groups)})
	}
	if len(contactFilter.Stages) > 0 {
		filter = append(filter, bson.E{Key: "stage", Value: in(contactFilter.Stages)})
	}
	if len(contactFilter.Areas) > 0 {
		areas := bson.A{}
		for _, area := range contactFilter.Areas {
			if area == "unknown" {
				areas = append(areas, "", nil)
				continue
			}
			areas = append(areas, area)
		}
		filter = append(filter, bson.E{Key: "area", Value: bson.D{{Key: "$in", Value: areas}}})
	}
	switch contactFilter.Consent {
	case entities.ContactConsentSubscribed:
		filter = append(filter, bson.E{Key: "opted_out_at", Value: nil})
	case entities.ContactConsentOptedOut:
		filter = append(filter, bson.E{Key: "opted_out_at", Value: bson.D{{Key: "$ne", Value: nil}}})
	}
	return filter
}

func mongoContactSort(params IndexParams) bson.D {
	sortBy := "updated_at"
	if params.SortBy == "name" {
		sortBy = "name"
	}

	direction := 1
	if params.SortBy == "" || params.SortDescending {
		direction = -1
	}

	return bson.D{
		{Key: sortBy, Value: direction},
		{Key: "_id", Value: direction},
	}
}

func mongoContactPhoneNumbersFilter(userID entities.UserID, phoneNumbers []string) bson.D {
	return bson.D{
		{Key: "user_id", Value: string(userID)},
		{Key: "phone_numbers", Value: bson.D{{Key: "$in", Value: phoneNumbers}}},
	}
}

func mongoContactIDFilter(userID entities.UserID, contactID uuid.UUID) bson.D {
	return bson.D{
		{Key: "user_id", Value: string(userID)},
		{Key: "_id", Value: contactID.String()},
	}
}
