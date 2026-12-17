default:
    just -l

test:
    go test ./...

test-build:
    nix build --no-link .#

clean:
    rm -rf work
    rm -rf tmp
    rm -f result

todo:
    forge issue list --state open

todo-json:
    forge issue list --state open --json
