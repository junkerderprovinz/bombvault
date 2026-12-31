package dbdump

import "io"

// redisPreamble finds the client, the address and the login. A server that
// asks for no password refuses a client that sends one, so the bare login goes
// first and a refusal moves on to what the container knows: the server's own
// arguments, its config file, then the variables people set beside them.
const redisPreamble = `given="${REDISCLI_AUTH:-}"
for v in BV_SERVER_PASSWORD REDIS_PASSWORD VALKEY_PASSWORD; do
  bv_secret "$v"
done
cli=$(command -v valkey-cli 2>/dev/null || command -v redis-cli 2>/dev/null) || exit 64
[ -n "$cli" ] || exit 64
bv_conf() {
  [ -r "${BV_SERVER_CONFIG:-}" ] || return 0
  sed -n "s/^[[:space:]]*$1[[:space:]][[:space:]]*//p" "$BV_SERVER_CONFIG" | tail -n 1 |
    sed -e 's/[[:space:]]*$//' -e 's/^"\(.*\)"$/\1/' -e "s/^'\(.*\)'$/\1/"
}
port="${BV_SERVER_PORT:-$(bv_conf port)}"; port="${port:-6379}"
socket="${BV_SERVER_SOCKET:-$(bv_conf unixsocket)}"
conn="-h 127.0.0.1 -p $port"
if [ "$port" = 0 ] && [ -n "$socket" ]; then conn="-s $socket"; fi
who=""
bv_login() {
  who=""; [ -z "$1" ] || who="--user $1"
  REDISCLI_AUTH="$2"; export REDISCLI_AUTH
  [ -n "$2" ] || unset REDISCLI_AUTH
  case "$("$cli" $conn $who ping </dev/null 2>&1)" in
    *NOAUTH*|*WRONGPASS*|*"AUTH failed"*|*"invalid password"*|*Unrecognized*) return 1 ;;
  esac
}
bv_settle() {
  account="${REDIS_USERNAME:-${VALKEY_USERNAME:-}}"; tried=""
  for secret in "${REDIS_PASSWORD:-}" "${VALKEY_PASSWORD:-}"; do
    { [ -n "$account" ] && [ -n "$secret" ]; } || continue
    bv_login "$account" "$secret" && return 0
  done
  bv_login "" "" && return 0
  for secret in "${BV_SERVER_PASSWORD:-}" "$(bv_conf requirepass)" "${REDIS_PASSWORD:-}" "${VALKEY_PASSWORD:-}" "$given"; do
    [ -n "$secret" ] || continue
    tried=y
    bv_login "" "$secret" && return 0
  done
  [ -n "$tried" ] || exit 66
}
bv_settle
`

const redisDumpTail = `set -- "$cli" $conn $who --rdb -
if timeout 1 true >/dev/null 2>&1; then set -- timeout "$max" "$@"; fi
echo "bombvault-dbdump-scope all" >&2
echo "bombvault-dbdump-pid $$" >&2
exec "$@"
`

// Valkey also reports the Redis version it stays compatible with, and sort
// puts its own line first.
const redisProbeTail = `bv_ask() { "$cli" $conn $who "$@" </dev/null 2>/dev/null | tr -d '\r'; }
version=$(bv_ask info server | sed -n -e '/^valkey_version:/p' -e '/^redis_version:/p' | sort -r | head -n 1)
[ -n "$version" ] || exit 0
echo "bombvault-dbdump-version $version"
bv_ask info keyspace | sed -n 's/^\(db[0-9]*\):keys=\([0-9]*\).*/\1 \2/p' | {
  total=0
  while read -r name keys; do
    echo "bombvault-dbdump-db $name"
    total=$((total + keys))
  done
  echo "bombvault-dbdump-items $total"
}
bv_ask info persistence | sed -n \
  -e 's/^aof_enabled:/bombvault-dbdump-set aof /p' \
  -e 's/^rdb_last_load_keys_expired:/bombvault-dbdump-set expired /p'
for key in dir dbfilename appendfilename; do
  echo "bombvault-dbdump-set $key $(bv_ask config get "$key" | sed -n 2p)"
done
exit 0
`

const redisReadyTail = `case "$("$cli" $conn $who ping </dev/null 2>&1)" in
  PONG*) exit 0 ;;
  *LOADING*) exit 75 ;;
esac
exit 1
`

const (
	// rdbEnd is the end marker of an RDB file and the checksum behind it.
	rdbEnd = 1 + 8
	// rdbTransferMark is what a server sends behind the file when it streams
	// it straight into the connection. redis-cli writes it to stdout with the
	// rest, and a server refuses to start on a file that still carries it.
	rdbTransferMark = 40
)

// rdbTrimmer passes an RDB file on without the transfer mark behind it. It
// holds back as many bytes as the end and the mark can take.
type rdbTrimmer struct {
	out  io.Writer
	held []byte
}

func (w *rdbTrimmer) Write(p []byte) (int, error) {
	w.held = append(w.held, p...)
	ready := len(w.held) - rdbEnd - rdbTransferMark
	if ready <= 0 {
		return len(p), nil
	}
	if _, err := w.out.Write(w.held[:ready]); err != nil {
		return 0, err
	}
	w.held = w.held[:copy(w.held, w.held[ready:])]
	return len(p), nil
}

func (w *rdbTrimmer) finish() error {
	if len(w.held) == rdbEnd+rdbTransferMark && w.held[0] == 0xff && isHex(w.held[rdbEnd:]) {
		w.held = w.held[:rdbEnd]
	}
	_, err := w.out.Write(w.held)
	return err
}

func isHex(b []byte) bool {
	for _, c := range b {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
