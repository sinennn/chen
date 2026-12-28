package interlude

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	sdk "github.com/quinnn-labs/interlude-go"
)

// Client is the server's Interlude connection. The query adapter keeps the
// existing route code small while all persistence calls go through Interlude.
type Client struct {
	api *sdk.Client
}

var client *Client

func InitClient() error {
	projectID := os.Getenv("INTERLUDE_PROJECT_ID")
	publishableKey := os.Getenv("INTERLUDE_PUBLISHABLE_KEY")
	secretKey := os.Getenv("INTERLUDE_SECRET_KEY")
	if projectID == "" || publishableKey == "" || secretKey == "" {
		return fmt.Errorf("INTERLUDE_PROJECT_ID, INTERLUDE_PUBLISHABLE_KEY, and INTERLUDE_SECRET_KEY must be set")
	}
	client = &Client{api: sdk.NewClient(
		sdk.WithProjectID(projectID),
		sdk.WithPublishableKey(publishableKey),
		sdk.WithAPIKey(secretKey),
	)}
	return nil
}

func GetClient() *Client { return client }

func (c *Client) GetUser(ctx context.Context, authorization string) (*sdk.EndUser, error) {
	return c.api.Auth.GetUser(ctx, authorization)
}

func (c *Client) UploadPublicFile(ctx context.Context, fileName, contentType string, body io.Reader, size int64) (string, error) {
	file, err := c.api.Storage.Upload(ctx, sdk.UploadInput{
		FileName: fileName, ContentType: contentType, Body: body, Size: size, Public: true,
	})
	if err != nil {
		return "", err
	}
	return file.URL, nil
}

func (c *Client) From(table string) *Query {
	// Interlude reserves "users" for its end-user identity pool. Imported
	// application profiles are exposed as source_users, so preserve the legacy
	// backend table name at this boundary.
	if table == "users" {
		table = "source_users"
	}
	return &Query{client: c, table: table, operation: "select", columns: "*"}
}

// pendingUsernamePrefix marks profiles whose owner has not picked a username.
// The column is NOT NULL and UNIQUE, so blanks cannot be stored; "~" is not
// allowed in real usernames, so these can never clash with one. Reads turn the
// marker back into "", which is what the app treats as "needs a username".
const pendingUsernamePrefix = "~pending:"

func PendingUsername(userID string) string { return pendingUsernamePrefix + userID }

func IsPendingUsername(username string) bool {
	return strings.HasPrefix(username, pendingUsernamePrefix)
}

func (q *Query) hidePendingUsername(row sdk.Row) {
	if q.table != "source_users" {
		return
	}
	if username, ok := row["username"].(string); ok && IsPendingUsername(username) {
		row["username"] = ""
	}
}

type OrderOpts struct{ Ascending bool }

type Query struct {
	client         *Client
	table          string
	operation      string
	columns        string
	filters        []sdk.Filter
	ins            []inFilter
	notIn          []inFilter
	jsonContains   map[string]any
	orGroups       [][]sdk.Filter
	prefixFilters  []prefixFilter
	builderErr     error
	orderBy, order string
	limit          int
	body           map[string]any
	countMode      string
}

type inFilter struct {
	column string
	values []string
}
type prefixFilter struct{ column, prefix string }

func (q *Query) Select(columns, count string, head bool) *Query {
	q.operation, q.columns, q.countMode = "select", columns, count
	return q
}
func (q *Query) Eq(column, value string) *Query {
	q.filters = append(q.filters, sdk.Filter{Column: column, Op: sdk.OpEq, Value: value})
	return q
}
func (q *Query) Neq(column, value string) *Query {
	q.filters = append(q.filters, sdk.Filter{Column: column, Op: sdk.OpNeq, Value: value})
	return q
}
func (q *Query) Gte(column, value string) *Query {
	q.filters = append(q.filters, sdk.Filter{Column: column, Op: sdk.OpGte, Value: value})
	return q
}
func (q *Query) Is(column, value string) *Query {
	q.filters = append(q.filters, sdk.Filter{Column: column, Op: sdk.OpIs, Value: value})
	return q
}
func (q *Query) In(column string, values []string) *Query {
	q.ins = append(q.ins, inFilter{column, values})
	return q
}
func (q *Query) Not(column, operator, value string) *Query {
	if operator == "in" {
		q.notIn = append(q.notIn, inFilter{column, parseIn(value)})
	}
	return q
}
func (q *Query) Or(expression, foreignTable string) *Query {
	branches, err := parseOr(expression)
	if err != nil {
		q.builderErr = err
		return q
	}
	q.orGroups = append(q.orGroups, branches...)
	for _, condition := range strings.Split(expression, ",") {
		bits := strings.SplitN(strings.Trim(condition, "and() "), ".", 3)
		if len(bits) == 3 && bits[1] == "ilike" {
			q.prefixFilters = append(q.prefixFilters, prefixFilter{bits[0], strings.TrimSuffix(bits[2], "%")})
		}
	}
	return q
}

func parseOr(expression string) ([][]sdk.Filter, error) {
	parts := splitTop(expression, ',')
	groups := make([][]sdk.Filter, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "and(") && strings.HasSuffix(part, ")") {
			part = part[4 : len(part)-1]
		}
		conditions := splitTop(part, ',')
		group := make([]sdk.Filter, 0, len(conditions))
		for _, condition := range conditions {
			bits := strings.SplitN(condition, ".", 3)
			if len(bits) != 3 {
				return nil, fmt.Errorf("unsupported Interlude OR filter %q", condition)
			}
			op := sdk.OpEq
			if bits[1] == "ilike" {
				op = sdk.OpContains
				value := strings.TrimSuffix(bits[2], "%")
				group = append(group, sdk.Filter{Column: bits[0], Op: op, Value: value})
				continue
			}
			if bits[1] != "eq" {
				return nil, fmt.Errorf("unsupported Interlude OR operator %q", bits[1])
			}
			group = append(group, sdk.Filter{Column: bits[0], Op: op, Value: bits[2]})
		}
		groups = append(groups, group)
	}
	return groups, nil
}
func splitTop(s string, separator byte) []string {
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		if s[i] == '(' {
			depth++
		} else if s[i] == ')' {
			depth--
		} else if s[i] == separator && depth == 0 {
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}
func parseIn(value string) []string { return strings.Split(strings.Trim(value, "()"), ",") }
func (q *Query) Order(column string, opts *OrderOpts) *Query {
	q.orderBy = column
	if opts != nil && opts.Ascending {
		q.order = "ASC"
	} else {
		q.order = "DESC"
	}
	return q
}
func (q *Query) Limit(limit int, foreignTable string) *Query { q.limit = limit; return q }
func (q *Query) Insert(value any, upsert bool, onConflict, returning, count string) *Query {
	q.operation = "insert"
	q.body = asRow(value)
	if upsert {
		q.operation = "upsert"
	}
	return q
}
func (q *Query) Upsert(value any, onConflict, returning, count string) *Query {
	q.operation = "upsert"
	q.body = asRow(value)
	return q
}
func (q *Query) Update(value any, returning, count string) *Query {
	q.operation = "update"
	q.body = asRow(value)
	return q
}
func (q *Query) Delete(returning, count string) *Query { q.operation = "delete"; return q }
func (q *Query) ContainsObject(column string, value any) *Query {
	if q.jsonContains == nil {
		q.jsonContains = map[string]any{}
	}
	q.jsonContains[column] = value
	return q
}

func asRow(value any) map[string]any {
	if row, ok := value.(map[string]any); ok {
		return row
	}
	data, _ := json.Marshal(value)
	row := map[string]any{}
	_ = json.Unmarshal(data, &row)
	return row
}

func (q *Query) Execute() ([]byte, int64, error) {
	if q.builderErr != nil {
		return nil, 0, q.builderErr
	}
	if (q.operation == "update" || q.operation == "delete") && len(q.filters) == 0 && len(q.ins) == 0 && len(q.orGroups) == 0 {
		return nil, 0, fmt.Errorf("refusing unfiltered Interlude mutation on %s", q.table)
	}
	ctx := context.Background()
	filters := append([]sdk.Filter(nil), q.filters...)
	for _, f := range q.notIn {
		for _, v := range f.values {
			filters = append(filters, sdk.Filter{Column: f.column, Op: sdk.OpNeq, Value: strings.Trim(v, "\" ")})
		}
	}
	if q.operation == "insert" {
		row, err := q.client.api.Table(q.table).Insert(ctx, q.body)
		q.hidePendingUsername(row)
		return encodeRows(row, err)
	}
	if q.operation == "upsert" {
		return q.executeUpsert(ctx, filters)
	}
	if q.operation == "select" && q.countMode == "exact" {
		summary, err := q.client.api.Table(q.table).Summarize(ctx, &sdk.SummarizeOptions{Measure: sdk.MeasureCount, Filters: filters})
		if err != nil {
			return nil, 0, err
		}
		var count int64
		if len(summary.Groups) > 0 {
			if n, ok := summary.Groups[0].Value.(json.Number); ok {
				count, _ = n.Int64()
			} else if n, ok := summary.Groups[0].Value.(float64); ok {
				count = int64(n)
			}
		}
		return []byte("[]"), count, nil
	}
	rows := make([]sdk.Row, 0)
	seen := map[string]bool{}
	groups := q.orGroups
	if len(groups) == 0 {
		groups = [][]sdk.Filter{{}}
	}
	for _, group := range groups {
		filterSets := [][]sdk.Filter{append(append([]sdk.Filter(nil), filters...), group...)}
		for _, in := range q.ins {
			next := make([][]sdk.Filter, 0, len(filterSets)*len(in.values))
			for _, fs := range filterSets {
				for _, v := range in.values {
					next = append(next, append(append([]sdk.Filter(nil), fs...), sdk.Filter{Column: in.column, Op: sdk.OpEq, Value: v}))
				}
			}
			filterSets = next
		}
		for _, fs := range filterSets {
			found, err := q.client.api.Table(q.table).List(ctx, &sdk.ListOptions{Filters: fs, Limit: q.limit, OrderBy: q.orderBy, Order: q.order})
			if err != nil {
				return nil, 0, err
			}
			for _, row := range found {
				q.hidePendingUsername(row)
				key := fmt.Sprint(row["id"])
				if !seen[key] {
					rows = append(rows, row)
					seen[key] = true
				}
			}
		}
	}
	if len(q.jsonContains) > 0 {
		kept := rows[:0]
		for _, row := range rows {
			if jsonContains(row, q.jsonContains) {
				kept = append(kept, row)
			}
		}
		rows = kept
	}
	if len(q.prefixFilters) > 0 {
		kept := rows[:0]
		for _, row := range rows {
			matched := false
			for _, filter := range q.prefixFilters {
				value, _ := row[filter.column].(string)
				if strings.HasPrefix(strings.ToLower(value), strings.ToLower(filter.prefix)) {
					matched = true
					break
				}
			}
			if matched {
				kept = append(kept, row)
			}
		}
		rows = kept
	}
	if q.limit > 0 && len(rows) > q.limit {
		rows = rows[:q.limit]
	}
	if q.operation == "update" || q.operation == "delete" {
		for _, row := range rows {
			id := fmt.Sprint(row["id"])
			if id == "<nil>" || id == "" {
				continue
			}
			var err error
			if q.operation == "update" {
				_, err = q.client.api.Table(q.table).Update(ctx, id, q.body)
			} else {
				err = q.client.api.Table(q.table).Delete(ctx, id)
			}
			if err != nil {
				return nil, 0, err
			}
		}
		return []byte("[]"), int64(len(rows)), nil
	}
	projected := project(rows, q.columns)
	data, err := json.Marshal(projected)
	return data, int64(len(rows)), err
}

func jsonContains(row sdk.Row, expected map[string]any) bool {
	for col, want := range expected {
		got, ok := row[col].(map[string]any)
		if !ok {
			return false
		}
		for key, value := range asRow(want) {
			if fmt.Sprint(got[key]) != fmt.Sprint(value) {
				return false
			}
		}
	}
	return true
}

func (q *Query) executeUpsert(ctx context.Context, filters []sdk.Filter) ([]byte, int64, error) {
	if len(filters) == 0 {
		for _, key := range []string{"user_id", "id"} {
			if v, ok := q.body[key]; ok {
				filters = append(filters, sdk.Filter{Column: key, Op: sdk.OpEq, Value: v})
				break
			}
		}
	}
	if len(filters) > 0 {
		rows, err := q.client.api.Table(q.table).List(ctx, &sdk.ListOptions{Filters: filters, Limit: 1})
		if err != nil {
			return nil, 0, err
		}
		if len(rows) > 0 {
			id := fmt.Sprint(rows[0]["id"])
			updated, err := q.client.api.Table(q.table).Update(ctx, id, q.body)
			return encodeRows(updated, err)
		}
	}
	row, err := q.client.api.Table(q.table).Insert(ctx, q.body)
	return encodeRows(row, err)
}
func encodeRows(row sdk.Row, err error) ([]byte, int64, error) {
	if err != nil {
		return nil, 0, err
	}
	b, e := json.Marshal([]sdk.Row{row})
	return b, 1, e
}
func project(rows []sdk.Row, columns string) []sdk.Row {
	if strings.TrimSpace(columns) == "" || strings.TrimSpace(columns) == "*" {
		return rows
	}
	parts := strings.Split(columns, ",")
	out := make([]sdk.Row, 0, len(rows))
	for _, row := range rows {
		dst := sdk.Row{}
		for _, part := range parts {
			col := strings.TrimSpace(part)
			if strings.Contains(col, "(") || strings.Contains(col, " ") {
				continue
			}
			if dot := strings.LastIndex(col, "."); dot >= 0 {
				col = col[dot+1:]
			}
			if v, ok := row[col]; ok {
				dst[col] = v
			}
		}
		out = append(out, dst)
	}
	return out
}
