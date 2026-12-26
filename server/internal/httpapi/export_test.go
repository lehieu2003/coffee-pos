package httpapi

// NewWithHasher là New với bộ băm riêng, để các test không phải chờ nhau.
var NewWithHasher = newHandler
