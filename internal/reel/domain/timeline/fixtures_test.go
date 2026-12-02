package timeline_test

import (
	"time"
	"unicode/utf8"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
	"github.com/pascalallen/reel/internal/reel/domain/storyboard"
)

type measurer struct{}

func (measurer) Advance(_ picture.Font, size float64, s string) float64 {
	return float64(utf8.RuneCountInString(s)) * size * 0.55
}

func (measurer) Extents(_ picture.Font, size float64) (float64, float64) {
	return 0.8 * size, 0.2 * size
}

func searchPipeline(th storyboard.Theme) storyboard.Storyboard {
	return storyboard.Storyboard{
		Video: "How a search pipeline answers a question",
		Theme: th,
		Scenes: []storyboard.Scene{
			{
				Kind:    storyboard.Title,
				Heading: "How a search pipeline answers a question",
				Note:    "From an uploaded file to a cited answer, one stage at a time",
			},
			{
				Kind:    storyboard.Flow,
				Heading: "Indexing and answering",
				Lanes: []storyboard.Lane{
					{Nodes: []storyboard.Node{{ID: "upload", Label: "Upload"}, {ID: "parse", Label: "Parser"}, {ID: "chunk", Label: "Chunker"}, {ID: "embed", Label: "Embedding worker"}}},
					{Nodes: []storyboard.Node{{ID: "query", Label: "Query API"}, {ID: "search", Label: "Vector search"}, {ID: "answer", Label: "Answer writer"}}},
				},
				Groups: []storyboard.Group{{Label: "Ingestion", Nodes: []string{"upload", "parse", "chunk"}}},
				Edges: []storyboard.Chain{
					{"upload", "parse", "chunk", "embed"},
					{"embed", "search"},
					{"query", "search", "answer"},
				},
				Steps: []storyboard.Step{
					{Focus: []storyboard.Chain{{"upload", "parse"}}, Say: "A file arrives and the parser pulls out its text."},
					{Focus: []storyboard.Chain{{"chunk", "embed"}}, Say: "The text is split into chunks, and each chunk becomes a vector."},
					{Focus: []storyboard.Chain{{"query", "search", "answer"}}, Say: "A question is searched against those vectors, and the best chunks shape the answer.", Hold: time.Second},
				},
			},
			{
				Kind:    storyboard.Points,
				Heading: "What to remember",
				Items: []string{
					"Good chunks matter more than a bigger model.",
					"Every answer cites the chunks it was written from.",
					"Re-index when the files change, not on every question.",
				},
			},
			{
				Kind:    storyboard.Outro,
				Heading: "Search is only as good as its chunks",
				Note:    "Thanks for watching",
			},
		},
	}
}

func orderService(th storyboard.Theme) storyboard.Storyboard {
	return storyboard.Storyboard{
		Video: "An order service",
		Theme: th,
		Scenes: []storyboard.Scene{
			{
				Kind:    storyboard.Flow,
				Heading: "Placing an order",
				Lanes: []storyboard.Lane{
					{Nodes: []storyboard.Node{
						{ID: "api", Label: "Order API"},
						{ID: "validate", Label: "Validator"},
						{ID: "price", Label: "Pricing"},
						{ID: "stock", Label: "Inventory"},
						{ID: "pay", Label: "Payments"},
						{ID: "ship", Label: "Shipping"},
					}},
				},
				Edges: []storyboard.Chain{
					{"api", "validate", "price", "stock", "pay", "ship"},
					{"validate", "stock"},
				},
				Steps: []storyboard.Step{
					{Focus: []storyboard.Chain{{"api", "validate"}}, Say: "An order comes in and is checked."},
					{Focus: []storyboard.Chain{{"price"}, {"stock"}}, Say: "It is priced, and the stock is reserved."},
					{Focus: []storyboard.Chain{{"pay", "ship"}}, Say: "Payment is taken and the parcel ships."},
				},
			},
		},
	}
}

func busyService(th storyboard.Theme) storyboard.Storyboard {
	return storyboard.Storyboard{
		Video: "A busy service",
		Theme: th,
		Scenes: []storyboard.Scene{
			{
				Kind:    storyboard.Flow,
				Heading: "Requests, services and storage",
				Lanes: []storyboard.Lane{
					{Nodes: []storyboard.Node{{ID: "client", Label: "Web client"}, {ID: "gateway", Label: "API gateway"}, {ID: "auth", Label: "Auth"}}},
					{Nodes: []storyboard.Node{{ID: "orders", Label: "Orders"}, {ID: "billing", Label: "Billing"}, {ID: "stock", Label: "Stock"}, {ID: "mail", Label: "Mailer"}}},
					{Nodes: []storyboard.Node{{ID: "db", Label: "Postgres"}, {ID: "queue", Label: "Job queue"}}},
				},
				Groups: []storyboard.Group{
					{Label: "Core services", Nodes: []string{"orders", "billing", "stock"}},
					{Label: "Storage", Nodes: []string{"db", "queue"}},
				},
				Edges: []storyboard.Chain{
					{"client", "gateway", "auth"},
					{"auth", "gateway"},
					{"gateway", "orders"},
					{"gateway", "billing"},
					{"orders", "stock"},
					{"orders", "db"},
					{"billing", "db"},
					{"stock", "queue", "mail"},
				},
				Steps: []storyboard.Step{
					{Focus: []storyboard.Chain{{"client", "gateway"}}, Say: "A request reaches the gateway."},
					{Focus: []storyboard.Chain{{"gateway", "auth", "gateway"}}, Say: "The gateway checks the token with Auth."},
					{Focus: []storyboard.Chain{{"gateway", "orders", "db"}, {"gateway", "billing", "db"}}, Say: "Orders and billing both write to Postgres."},
					{Focus: []storyboard.Chain{{"orders", "stock", "queue", "mail"}}, Say: "Stock is reserved and a mail job is queued."},
				},
			},
		},
	}
}
