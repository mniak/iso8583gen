// Package iso8583 encodes and decodes messages using a shared [Spec].
// Use [GenericMessage] for dynamic fields or [Scanner] to inspect a frame
// in field order. A scanner's byte slices borrow the input buffer.
//
// For multiple messages on a stream, supply [WithFramer] to the encoder
// and decoder. Without framing the decoder reads a single message to EOF.
// Observers receive unmasked data; apply [Redact] before logging events.
package iso8583
