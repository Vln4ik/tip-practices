package db

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const LocalURI = "mongodb://pz8local:local-demo-only@127.0.0.1:27017/?authSource=admin"

func ConnectMongo(ctx context.Context, uri string) (*mongo.Client, error) {
	dial, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	client, err := mongo.Connect(dial, options.Client().ApplyURI(uri).SetServerSelectionTimeout(3*time.Second))
	if err != nil {
		return nil, fmt.Errorf("initialize MongoDB client: %w", err)
	}
	ping, cancelPing := context.WithTimeout(dial, 3*time.Second)
	defer cancelPing()
	if err := client.Ping(ping, nil); err != nil {
		Disconnect(client)
		return nil, fmt.Errorf("ping MongoDB: %w", err)
	}
	return client, nil
}

func Disconnect(client *mongo.Client) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return client.Disconnect(ctx)
}
