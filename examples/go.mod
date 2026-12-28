module github.com/mniak/iso8583gen/examples

go 1.26.0

require (
	github.com/mniak/iso8583gen v0.0.2
	github.com/mniak/iso8583gen/contrib/ondari v0.0.0
	github.com/mniak/ondari v0.3.0
)

require github.com/mniak/tlv v0.0.3 // indirect

replace github.com/mniak/iso8583gen => ..

replace github.com/mniak/iso8583gen/contrib/ondari => ../contrib/ondari
