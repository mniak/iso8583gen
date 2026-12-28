# Examples of iso8583gen, a nested Go module. Every directory with generated
# code carries a Makefile of its own; this one drives all of them at once.
#
#	make           regenerate every example
#	make build     regenerate and compile the module
#	make test      regenerate and run the tests
#	make run       regenerate and run every runnable example
#	make run-tcp   run one of them
#	make clean     remove the generated files

GENERATED := pipe tcp
RUNNABLE  := pipe custom-format ondari tcp catalog

.PHONY: all generate fmt build test run clean $(RUNNABLE:%=run-%)

all: generate

generate fmt clean:
	for dir in $(GENERATED); do $(MAKE) -C $$dir $@ || exit 1; done

build: generate
	go build ./...

test: generate
	go test ./...

run: $(RUNNABLE:%=run-%)

$(RUNNABLE:%=run-%): run-%: generate
	go run ./$*
