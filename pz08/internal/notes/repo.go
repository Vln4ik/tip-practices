package notes

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	ErrNotFound   = errors.New("not_found")
	ErrConflict   = errors.New("duplicate_title")
	ErrTitle      = errors.New("title_required")
	ErrEmptyPatch = errors.New("empty_patch")
)

type Repo struct{ col *mongo.Collection }

func NewRepo(ctx context.Context, database *mongo.Database) (*Repo, error) {
	col := database.Collection("notes")
	// Creating the indexes also creates the collection on the first startup.
	_, err := col.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "title", Value: 1}}, Options: options.Index().SetUnique(true)},
		{Keys: bson.D{{Key: "title", Value: "text"}}, Options: options.Index().SetName("title_text").SetDefaultLanguage("none")},
		{Keys: bson.D{{Key: "expiresAt", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(0)},
		{Keys: bson.D{{Key: "createdAt", Value: -1}, {Key: "_id", Value: -1}}},
	})
	if err != nil {
		return nil, err
	}
	return &Repo{col: col}, nil
}

func translate(err error) error {
	switch {
	case errors.Is(err, mongo.ErrNoDocuments):
		return ErrNotFound
	case mongo.IsDuplicateKeyError(err):
		return ErrConflict
	default:
		return err
	}
}

func bsonDate(t time.Time) time.Time { return t.UTC().Truncate(time.Millisecond) }

func (r *Repo) Create(ctx context.Context, title, content string, expiresAt *time.Time) (Note, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Note{}, ErrTitle
	}
	now := bsonDate(time.Now())
	n := Note{ID: primitive.NewObjectID(), Title: title, Content: content, CreatedAt: now, UpdatedAt: now}
	if expiresAt != nil {
		d := bsonDate(*expiresAt)
		n.ExpiresAt = &d
	}
	if _, err := r.col.InsertOne(ctx, n); err != nil {
		return Note{}, translate(err)
	}
	return n, nil
}

func idFilter(hex string) (bson.M, error) {
	id, err := primitive.ObjectIDFromHex(hex)
	if err != nil {
		return nil, ErrNotFound
	}
	return bson.M{"_id": id}, nil
}

func (r *Repo) ByID(ctx context.Context, hex string) (Note, error) {
	filter, err := idFilter(hex)
	if err != nil {
		return Note{}, err
	}
	var n Note
	err = r.col.FindOne(ctx, filter).Decode(&n)
	return n, translate(err)
}

func (r *Repo) List(ctx context.Context, p ListOptions) ([]Note, string, error) {
	if p.Limit <= 0 || p.Limit > 200 {
		p.Limit = 20
	}
	if p.Skip < 0 {
		p.Skip = 0
	}
	filter := bson.M{}
	if q := strings.TrimSpace(p.Query); q != "" {
		filter["$text"] = bson.M{"$search": q}
	}
	find := options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "_id", Value: -1}}).SetSkip(p.Skip).SetLimit(p.Limit)
	if p.Cursor {
		if p.After != nil {
			filter["_id"] = bson.M{"$lt": *p.After}
		}
		find.SetSort(bson.D{{Key: "_id", Value: -1}}).SetSkip(0).SetLimit(p.Limit + 1)
	}
	cur, err := r.col.Find(ctx, filter, find)
	if err != nil {
		return nil, "", err
	}
	defer cur.Close(ctx)
	items := make([]Note, 0)
	if err := cur.All(ctx, &items); err != nil {
		return nil, "", err
	}
	next := ""
	if p.Cursor && int64(len(items)) > p.Limit {
		items = items[:p.Limit]
		next = items[len(items)-1].ID.Hex()
	}
	return items, next, nil
}

func (r *Repo) Update(ctx context.Context, hex string, in Changes) (Note, error) {
	filter, err := idFilter(hex)
	if err != nil {
		return Note{}, err
	}
	if in.Title == nil && in.Content == nil && !in.SetExpiry {
		return Note{}, ErrEmptyPatch
	}
	set := bson.M{"updatedAt": bsonDate(time.Now())}
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" {
			return Note{}, ErrTitle
		}
		set["title"] = t
	}
	if in.Content != nil {
		set["content"] = *in.Content
	}
	update := bson.M{"$set": set}
	if in.SetExpiry {
		if in.ExpiresAt == nil {
			update["$unset"] = bson.M{"expiresAt": ""}
		} else {
			set["expiresAt"] = bsonDate(*in.ExpiresAt)
		}
	}
	var n Note
	err = r.col.FindOneAndUpdate(ctx, filter, update, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&n)
	return n, translate(err)
}

func (r *Repo) Delete(ctx context.Context, hex string) error {
	filter, err := idFilter(hex)
	if err != nil {
		return err
	}
	res, err := r.col.DeleteOne(ctx, filter)
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repo) Statistics(ctx context.Context) (Stats, error) {
	length := bson.M{"$strLenCP": bson.M{"$ifNull": bson.A{"$content", ""}}}
	pipeline := mongo.Pipeline{
		bson.D{{Key: "$group", Value: bson.M{"_id": nil, "count": bson.M{"$sum": 1}, "avgContentLength": bson.M{"$avg": length}}}},
	}
	cur, err := r.col.Aggregate(ctx, pipeline)
	if err != nil {
		return Stats{}, err
	}
	defer cur.Close(ctx)
	var s Stats
	if cur.Next(ctx) {
		err = cur.Decode(&s)
	} else {
		err = cur.Err()
	}
	return s, err
}
