package entity

// HelloResponse contains the greeting returned by the hello endpoint.
type HelloResponse struct {
	Message string `json:"message" example:"hello"`
}

// Greeting is a stored greeting identified by a positive ID.
type Greeting struct {
	ID      int64  `json:"id" example:"1"`
	Message string `json:"message" example:"hello"`
}
