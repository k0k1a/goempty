package entity

// HelloResponse contains the greeting returned by the hello endpoint.
type HelloResponse struct {
	Message string `json:"message" example:"hello"` // 返回的问候内容
}

// Greeting is a stored greeting identified by a positive ID.
type Greeting struct {
	ID      int64  `json:"id" example:"1"`          // 问候记录 ID
	Message string `json:"message" example:"hello"` // 问候内容
}
