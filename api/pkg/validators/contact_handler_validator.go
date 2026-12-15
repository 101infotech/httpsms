package validators

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"mime/multipart"
	"net/mail"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/NdoleStudio/httpsms/pkg/entities"
	"github.com/NdoleStudio/httpsms/pkg/requests"
	"github.com/NdoleStudio/httpsms/pkg/telemetry"
	"github.com/NdoleStudio/stacktrace"
	"github.com/google/uuid"
	"github.com/nyaruka/phonenumbers"
	"github.com/thedevsaddam/govalidator"
)

const (
	maxContactBatch          = 1000
	maxContactUploadRows     = 5000
	maxContactUploadBytes    = 2 * 1024 * 1024
	contactUploadDocumentKey = "document"
	contactUploadContactsKey = "contacts"
	contactCSVColumnName     = "Name"
	contactCSVColumnBusiness = "BusinessName"
	maxContactBusinessName   = 255
	contactCSVColumnEmails   = "Emails"
	contactCSVColumnPhones   = "PhoneNumbers"
	contactCSVColumnGroups   = "Groups"
	contactCSVColumnBrands   = "Brands"
	contactCSVColumnInterest = "Interests"
	contactCSVColumnStage    = "Stage"
	contactCSVColumnArea     = "Area"
	contactCSVColumnOptedOut = "OptedOut"
	contactCSVColumnOptOut   = "OptOutReason"
	contactCSVContentType    = "text/csv"
	contactCSVContentTypeAlt = "application/csv"
	contactCSVContentTypeBin = "application/octet-stream"
	contactCSVContentTypeXls = "application/vnd.ms-excel"
)

// ContactHandlerValidator validates models used in handlers.ContactHandler
type ContactHandlerValidator struct {
	validator
	logger telemetry.Logger
	tracer telemetry.Tracer
}

// NewContactHandlerValidator creates a new handlers.ContactHandler validator
func NewContactHandlerValidator(
	logger telemetry.Logger,
	tracer telemetry.Tracer,
) (v *ContactHandlerValidator) {
	return &ContactHandlerValidator{
		logger: logger.WithService(fmt.Sprintf("%T", v)),
		tracer: tracer,
	}
}

// ValidateStore validates a contact create request.
func (validator *ContactHandlerValidator) ValidateStore(_ context.Context, request requests.ContactStoreRequest) url.Values {
	result := url.Values{}

	if len(request.Contacts) == 0 {
		result.Add(contactUploadContactsKey, "You must provide at least one contact.")
		return result
	}

	if len(request.Contacts) > maxContactBatch {
		result.Add(contactUploadContactsKey, fmt.Sprintf("You cannot create more than %d contacts in one request.", maxContactBatch))
		return result
	}

	for index, item := range request.Contacts {
		validator.validateItem(result, contactUploadContactsKey, "Contact", index+1, item)
	}

	return result
}

// ValidateUpdate validates a contact update request.
func (validator *ContactHandlerValidator) ValidateUpdate(_ context.Context, request requests.ContactUpdateRequest) url.Values {
	result := url.Values{}
	validator.validateItem(result, contactUploadContactsKey, "Contact", 1, request.ToItem())
	return result
}

func contactStageList() string {
	values := make([]string, 0, len(entities.ContactStages))
	for _, stage := range entities.ContactStages {
		values = append(values, string(stage))
	}
	return strings.Join(values, ", ")
}

// ValidateGroupRename validates a contact group rename request.
func (validator *ContactHandlerValidator) ValidateGroupRename(_ context.Context, request requests.ContactGroupRename) url.Values {
	return validator.ValidateGroupName(request.Name)
}

// ValidateGroupName validates a contact group label.
func (validator *ContactHandlerValidator) ValidateGroupName(name string) url.Values {
	result := url.Values{}

	name = strings.TrimSpace(name)
	if name == "" {
		result.Add("name", "The group name is required.")
		return result
	}

	if utf8.RuneCountInString(name) > entities.MaxContactGroupNameLength {
		result.Add("name", fmt.Sprintf("The group name must not be longer than %d characters.", entities.MaxContactGroupNameLength))
	}

	return result
}

// ValidateIndex validates a contact index request.
func (validator *ContactHandlerValidator) ValidateIndex(_ context.Context, request requests.ContactIndex) url.Values {
	result := govalidator.New(govalidator.Options{
		Data: &request,
		Rules: govalidator.MapData{
			"limit":    []string{"required", "numeric"},
			"skip":     []string{"required", "numeric"},
			"query":    []string{"max:100"},
			"group":    []string{"max:50"},
			"brand":    []string{"max:50"},
			"interest": []string{"max:50"},
			"stage":    []string{"in:" + strings.ReplaceAll(contactStageList(), " ", "")},
			"area":     []string{"in:valley,outside,unknown"},
			"consent":  []string{"in:subscribed,opted_out"},
			"sort_by":  []string{"in:name,updated_at"},
		},
	}).ValidateStruct()

	if limit, err := strconv.Atoi(request.Limit); request.Limit != "" && err == nil {
		if limit < 1 || limit > 100 {
			result.Add("limit", "The limit must be between 1 and 100.")
		}
	}

	if request.Segment != "" {
		if _, err := uuid.Parse(request.Segment); err != nil {
			result.Add("segment", "The segment must be a valid segment ID.")
		}
	}

	if skip, err := strconv.Atoi(request.Skip); request.Skip != "" && err == nil {
		if skip < 0 {
			result.Add("skip", "The skip must be greater than or equal to 0.")
		}
	}

	return result
}

// ValidateUpload parses and validates a CSV contacts upload.
func (validator *ContactHandlerValidator) ValidateUpload(ctx context.Context, userID entities.UserID, header *multipart.FileHeader) ([]requests.ContactItem, url.Values) {
	_, span, ctxLogger := validator.tracer.StartWithLogger(ctx, validator.logger)
	defer span.End()

	result := url.Values{}
	if header == nil {
		result.Add(contactUploadDocumentKey, "The CSV file is required.")
		return nil, result
	}

	if !isContactCSVFile(header) {
		ctxLogger.Error(stacktrace.NewErrorf("cannot parse file [%s] for user [%s] with content type [%s]", header.Filename, userID, header.Header.Get("Content-Type")))
		result.Add(contactUploadDocumentKey, fmt.Sprintf("The file [%s] is not a valid CSV file. Only CSV files are supported.", header.Filename))
		return nil, result
	}

	content, errors := validator.parseContactUploadBytes(ctxLogger, userID, header)
	if len(errors) != 0 {
		return nil, errors
	}

	rows, errors := validator.parseContactCSV(ctxLogger, userID, header.Filename, content)
	if len(errors) != 0 {
		return nil, errors
	}

	if len(rows) > maxContactUploadRows {
		result.Add(contactUploadDocumentKey, fmt.Sprintf("The uploaded file must contain no more than %d records.", maxContactUploadRows))
		return nil, result
	}

	items := make([]requests.ContactItem, 0, len(rows))
	for _, row := range rows {
		// Sanitize each row exactly like the JSON create path (SanitizeContactItem)
		// before validating it, so both entry points accept and normalize the same
		// phone/email formats. Row-indexed error messages are preserved because the
		// row number is still passed to validateItem.
		item := requests.SanitizeContactItem(requests.ContactItem{
			Name:         row.values[contactCSVColumnName],
			BusinessName: row.values[contactCSVColumnBusiness],
			Emails:       splitContactMultiValue(row.values[contactCSVColumnEmails]),
			PhoneNumbers: splitContactMultiValue(row.values[contactCSVColumnPhones]),
			Groups:       splitContactMultiValue(row.values[contactCSVColumnGroups]),
			Brands:       splitContactMultiValue(row.values[contactCSVColumnBrands]),
			Interests:    splitContactMultiValue(row.values[contactCSVColumnInterest]),
			Stage:        row.values[contactCSVColumnStage],
			Area:         row.values[contactCSVColumnArea],
			OptedOut:     parseContactBool(row.values[contactCSVColumnOptedOut]),
			OptOutReason: row.values[contactCSVColumnOptOut],
			Properties:   row.properties,
		})
		items = append(items, item)
		validator.validateItem(result, contactUploadDocumentKey, "Row", row.number, item)
	}

	if len(items) == 0 {
		result.Add(contactUploadDocumentKey, "The uploaded file must contain at least one contact.")
	}

	return items, result
}

func (validator *ContactHandlerValidator) validateItem(result url.Values, key string, label string, index int, item requests.ContactItem) {
	prefix := fmt.Sprintf("%s [%d]", label, index)

	if strings.TrimSpace(item.Name) == "" {
		result.Add(key, fmt.Sprintf("%s: The name is required.", prefix))
	}

	if len([]rune(item.BusinessName)) > maxContactBusinessName {
		result.Add(key, fmt.Sprintf("%s: The business name must be at most %d characters.", prefix, maxContactBusinessName))
	}

	if !hasNonEmptyValue(item.PhoneNumbers) {
		result.Add(key, fmt.Sprintf("%s: At least one phone number is required.", prefix))
	}

	for _, number := range item.PhoneNumbers {
		cleanNumber := strings.TrimSpace(number)
		if cleanNumber == "" {
			result.Add(key, fmt.Sprintf("%s: The phone number is required.", prefix))
			continue
		}

		parsed, err := phonenumbers.Parse(cleanNumber, phonenumbers.UNKNOWN_REGION)
		if err != nil || !phonenumbers.IsValidNumber(parsed) {
			result.Add(key, fmt.Sprintf("%s: The phone number [%s] is not a valid E.164 phone number.", prefix, cleanNumber))
		}
	}

	for _, email := range item.Emails {
		cleanEmail := strings.TrimSpace(email)
		if cleanEmail == "" {
			result.Add(key, fmt.Sprintf("%s: The email is not a valid email address.", prefix))
			continue
		}

		address, err := mail.ParseAddress(cleanEmail)
		if err != nil || address.Address != cleanEmail {
			result.Add(key, fmt.Sprintf("%s: The email [%s] is not a valid email address.", prefix, cleanEmail))
		}
	}

	if len(item.Groups) > entities.MaxContactGroups {
		result.Add(key, fmt.Sprintf("%s: A contact cannot belong to more than %d groups.", prefix, entities.MaxContactGroups))
	}

	if item.Stage != "" {
		if _, ok := entities.ParseContactStage(item.Stage); !ok {
			result.Add(key, fmt.Sprintf("%s: The stage [%s] must be one of [%s].", prefix, item.Stage, contactStageList()))
		}
	}

	if _, ok := entities.ParseContactArea(item.Area); !ok {
		result.Add(key, fmt.Sprintf("%s: The area [%s] must be one of [valley, outside, unknown].", prefix, item.Area))
	}

	if len(item.Brands) > entities.MaxContactLabels || len(item.Interests) > entities.MaxContactLabels {
		result.Add(key, fmt.Sprintf("%s: A contact cannot have more than %d brands or interests.", prefix, entities.MaxContactLabels))
	}

	if len(item.Properties) > entities.MaxContactProperties {
		result.Add(key, fmt.Sprintf("%s: A contact cannot have more than %d properties.", prefix, entities.MaxContactProperties))
	}
	for name, value := range item.Properties {
		if utf8.RuneCountInString(name) > entities.MaxContactPropertyLength || utf8.RuneCountInString(value) > entities.MaxContactPropertyLength {
			result.Add(key, fmt.Sprintf("%s: The property [%s] must not be longer than %d characters.", prefix, name, entities.MaxContactPropertyLength))
		}
	}

	if utf8.RuneCountInString(item.OptOutReason) > maxContactBusinessName {
		result.Add(key, fmt.Sprintf("%s: The opt-out reason must be at most %d characters.", prefix, maxContactBusinessName))
	}

	for _, group := range item.Groups {
		cleanGroup := strings.TrimSpace(group)
		if cleanGroup == "" {
			result.Add(key, fmt.Sprintf("%s: The group name cannot be empty.", prefix))
			continue
		}

		if utf8.RuneCountInString(cleanGroup) > entities.MaxContactGroupNameLength {
			result.Add(key, fmt.Sprintf("%s: The group name [%s] must not be longer than %d characters.", prefix, cleanGroup, entities.MaxContactGroupNameLength))
		}
	}
}

func (validator *ContactHandlerValidator) parseContactUploadBytes(ctxLogger telemetry.Logger, userID entities.UserID, header *multipart.FileHeader) ([]byte, url.Values) {
	result := url.Values{}

	if header.Size > maxContactUploadBytes {
		result.Add(contactUploadDocumentKey, "The CSV file must be less than or equal to 2 MB.")
		return nil, result
	}

	file, err := header.Open()
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot open file [%s] for reading for user [%s]", header.Filename, userID))
		result.Add(contactUploadDocumentKey, fmt.Sprintf("Cannot open the uploaded file [%s].", header.Filename))
		return nil, result
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			ctxLogger.Error(stacktrace.Propagatef(closeErr, "cannot close file [%s] for user [%s]", header.Filename, userID))
		}
	}()

	content, err := io.ReadAll(io.LimitReader(file, maxContactUploadBytes+1))
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot read file [%s] for user [%s]", header.Filename, userID))
		result.Add(contactUploadDocumentKey, fmt.Sprintf("Cannot read the uploaded file [%s].", header.Filename))
		return nil, result
	}

	if len(content) > maxContactUploadBytes {
		result.Add(contactUploadDocumentKey, "The CSV file must be less than or equal to 2 MB.")
		return nil, result
	}

	return content, result
}

type contactCSVRow struct {
	number     int
	values     map[string]string
	properties map[string]string
}

func (validator *ContactHandlerValidator) parseContactCSV(ctxLogger telemetry.Logger, userID entities.UserID, filename string, content []byte) ([]contactCSVRow, url.Values) {
	result := url.Values{}
	reader := csv.NewReader(bytes.NewReader(content))
	reader.TrimLeadingSpace = true

	headers, err := reader.Read()
	if err == io.EOF {
		result.Add(contactUploadDocumentKey, fmt.Sprintf("Cannot parse the uploaded CSV file [%s]. The file is empty.", filename))
		return nil, result
	}
	if err != nil {
		ctxLogger.Error(stacktrace.Propagatef(err, "cannot read CSV header from file [%s] for user [%s]", filename, userID))
		result.Add(contactUploadDocumentKey, fmt.Sprintf("Cannot parse the uploaded CSV file [%s]. Use the official httpSMS contacts template.", filename))
		return nil, result
	}

	columnIndexes, propertyIndexes, ok := contactCSVColumnIndexes(headers)
	if !ok {
		result.Add(contactUploadDocumentKey, "The uploaded CSV file must contain the columns [Name, PhoneNumbers].")
		return nil, result
	}

	reader.FieldsPerRecord = len(headers)

	var rows []contactCSVRow
	for rowNumber := 2; ; rowNumber++ {
		record, readErr := reader.Read()
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			ctxLogger.Error(stacktrace.Propagatef(readErr, "cannot read CSV row [%d] from file [%s] for user [%s]", rowNumber, filename, userID))
			result.Add(contactUploadDocumentKey, fmt.Sprintf("Cannot parse the uploaded CSV file [%s]. Use the official httpSMS contacts template.", filename))
			return nil, result
		}

		values := make(map[string]string, len(columnIndexes))
		for column, index := range columnIndexes {
			values[column] = record[index]
		}
		properties := make(map[string]string, len(propertyIndexes))
		for key, index := range propertyIndexes {
			if value := strings.TrimSpace(record[index]); value != "" {
				properties[key] = value
			}
		}
		row := contactCSVRow{number: rowNumber, values: values, properties: properties}
		rows = append(rows, row)
		if len(rows) > maxContactUploadRows {
			return rows, result
		}
	}

	return rows, result
}

// contactCSVColumns are the known upload columns, matched in any casing and
// with or without spaces. Any other column becomes a contact property.
var contactCSVColumns = []string{
	contactCSVColumnName, contactCSVColumnBusiness, contactCSVColumnEmails, contactCSVColumnPhones,
	contactCSVColumnGroups, contactCSVColumnBrands, contactCSVColumnInterest, contactCSVColumnStage,
	contactCSVColumnArea, contactCSVColumnOptedOut, contactCSVColumnOptOut,
}

func contactCSVColumnIndexes(headers []string) (map[string]int, map[string]int, bool) {
	indexes := map[string]int{}
	properties := map[string]int{}
	for index, header := range headers {
		trimmed := strings.TrimSpace(strings.TrimPrefix(header, "\uFEFF"))
		key := strings.ToLower(strings.NewReplacer(" ", "", "_", "").Replace(trimmed))
		matched := false
		for _, column := range contactCSVColumns {
			if key == strings.ToLower(column) {
				indexes[column] = index
				matched = true
				break
			}
		}
		if !matched && trimmed != "" {
			properties[trimmed] = index
		}
	}

	for _, column := range []string{contactCSVColumnName, contactCSVColumnPhones} {
		if _, ok := indexes[column]; !ok {
			return nil, nil, false
		}
	}

	return indexes, properties, true
}

// parseContactBool reads yes/no style CSV values; an empty value returns nil.
func parseContactBool(value string) *bool {
	var result bool
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "yes", "y", "true", "1", "opted_out", "opted out":
		result = true
	case "no", "n", "false", "0", "subscribed":
		result = false
	default:
		return nil
	}
	return &result
}

func isContactCSVFile(header *multipart.FileHeader) bool {
	if strings.ToLower(filepath.Ext(header.Filename)) != ".csv" {
		return false
	}

	contentType := strings.ToLower(strings.TrimSpace(header.Header.Get("Content-Type")))
	if index := strings.Index(contentType, ";"); index >= 0 {
		contentType = strings.TrimSpace(contentType[:index])
	}

	return contentType == "" ||
		contentType == contactCSVContentType ||
		contentType == contactCSVContentTypeAlt ||
		contentType == contactCSVContentTypeBin ||
		contentType == contactCSVContentTypeXls
}

func splitContactMultiValue(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}

	var result []string
	for _, item := range strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';'
	}) {
		item = strings.TrimSpace(item)
		if item != "" {
			result = append(result, item)
		}
	}

	return result
}

func hasNonEmptyValue(values []string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}
