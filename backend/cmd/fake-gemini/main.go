// Command fake-gemini serves the local Gemini stand-in (internal/fakegemini) for the local
// stack and QA. It is never deployed to Google Cloud.
//
// Environment:
//
//	FAKE_GEMINI_PORT           listen port (default 8090)
//	FAKE_GEMINI_REQUIRE_TOKEN  if set, generateContent calls must send this bearer token
package main

import (
	"log"
	"net/http"
	"os"

	"voice-book-keeper/backend/internal/fakegemini"
)

func main() {
	port := os.Getenv("FAKE_GEMINI_PORT")
	if port == "" {
		port = "8090"
	}
	srv := fakegemini.New(fakegemini.Options{RequireToken: os.Getenv("FAKE_GEMINI_REQUIRE_TOKEN")})
	log.Printf("fake-gemini listening :%s (test stand-in, not a model)", port)
	log.Fatal(http.ListenAndServe(":"+port, srv))
}
