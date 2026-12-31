package dbdump

// mongoPreamble finds the root account and defines bv_js, which runs one line
// of JavaScript as that account. The line goes in on stdin, where the password
// is not on any command line, and the shell then prints its prompt in front of
// the output, so only what follows the protocol's own prefix counts. The prefix
// is put together inside the line, so an echo of the line is never taken for an
// answer.
const mongoPreamble = `for v in MONGO_INITDB_ROOT_USERNAME MONGO_INITDB_ROOT_PASSWORD MONGODB_INITDB_ROOT_USERNAME MONGODB_INITDB_ROOT_PASSWORD; do
  bv_secret "$v"
done
user="${MONGO_INITDB_ROOT_USERNAME:-${MONGODB_INITDB_ROOT_USERNAME:-}}"
pw="${MONGO_INITDB_ROOT_PASSWORD:-${MONGODB_INITDB_ROOT_PASSWORD:-}}"
{ [ -n "$user" ] && [ -n "$pw" ]; } || { user=""; pw=""; }
port="${BV_SERVER_PORT:-27017}"
shell=$(command -v mongosh 2>/dev/null || command -v mongo 2>/dev/null)
bv_quote() {
  sed -e 's/\\/\\\\/g' -e 's/"/\\"/g' <<EOF
$1
EOF
}
bv_js() {
  "$shell" --quiet --norc --host 127.0.0.1 --port "$port" admin 2>/dev/null <<EOF | sed -n 's/^.*\(bombvault-dbdump-\)/\1/p'
var mark = "bombvault" + "-dbdump-", account = "$(bv_quote "$user")", word = "$(bv_quote "$pw")", member = "$(bv_quote "${BV_REPLICA_HOST:-}")"; try { var root = db.getSiblingDB("admin"); var login = !account || root.auth(account, word); var hello = root.runCommand({ isMaster: 1 }); $1 } catch (e) { print(mark + "error"); }
EOF
}
`

// One collection at a time keeps the order of the archive the same from night
// to night, so an unchanged database costs the repository next to nothing.
// mongodump reads the password from stdin when it is given a user without one.
const mongoDumpTail = `command -v mongodump >/dev/null 2>&1 || exit 64
set -- mongodump --host 127.0.0.1 --port "$port" --numParallelCollections 1 --archive
[ -z "$user" ] || set -- "$@" --username "$user" --authenticationDatabase admin
if timeout 1 true >/dev/null 2>&1; then set -- timeout "$max" "$@"; fi
echo "bombvault-dbdump-scope all" >&2
echo "bombvault-dbdump-pid $$" >&2
exec "$@" <<EOF
$pw
EOF
`

const mongoProbeTail = `echo "bombvault-dbdump-version $(mongod --version 2>/dev/null | sed -n '/^db version/p')"
[ -n "$shell" ] || exit 0
bv_js 'if (hello.setName) { print(mark + "set members " + ((hello.hosts || []).length + (hello.passives || []).length + (hello.arbiters || []).length)); print(mark + "set host " + hello.me); } var list = root.runCommand({ listDatabases: 1, nameOnly: true }).databases, items = 0; for (var i = 0; i < list.length; i++) { var name = list[i].name; if (name === "admin" || name === "config" || name === "local") continue; print(mark + "db " + name); var names = db.getSiblingDB(name).getCollectionNames(); for (var j = 0; j < names.length; j++) { if (names[j].indexOf("system.") !== 0) items++; } } print(mark + "items " + items);'
exit 0
`

// The entrypoint creates the root account under a temporary server on the same
// port, so nothing counts while it still runs. A server started with a replica
// set name takes no writes until the set exists, and an emptied data folder has
// lost it, so the check sets it up again with the member it had.
const mongoReadyTail = entrypointRunning + `entrypoint_running && exit 1
[ -n "$shell" ] || exit 64
case "$(bv_js 'if (hello.isreplicaset && member) { var given = root.runCommand({ getCmdLineOpts: 1 }).parsed.replication; root.runCommand({ replSetInitiate: { _id: given.replSetName || given.replSet, members: [{ _id: 0, host: member }] } }); } if (login && hello.ismaster) print(mark + "ready");')" in
  *bombvault-dbdump-ready*) exit 0 ;;
esac
exit 1
`

// No --drop: the archive holds the accounts too, and dropping them first would
// take away the one this import runs under.
const mongoImportTail = `command -v mongorestore >/dev/null 2>&1 || exit 64
set -- mongorestore --host 127.0.0.1 --port "$port" --archive
[ -n "$user" ] || exec "$@"
set -- "$@" --username "$user" --authenticationDatabase admin
{
  cat <<EOF
$pw
EOF
  cat
} | "$@"
`
