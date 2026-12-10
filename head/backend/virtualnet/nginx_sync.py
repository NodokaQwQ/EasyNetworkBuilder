"""Source inventory and in-place editing based on nginx -T."""
import glob
import signal
from collections import Counter


MAX_DUMP = 8 * 1024 * 1024
MAX_FILE = 256 * 1024
MARKER = re.compile(rb"^# configuration file (/[^\r\n]+):\n", re.MULTILINE)
TOKEN = re.compile(r'''\s+|\#[^\n]*|[{};]|(?:\\.|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\$\{[^}]*\}|[^\s{};#'"\\])+''')
SENSITIVE = re.compile(r"-----BEGIN [^-\r\n]*PRIVATE KEY-----|\b(?:ssl_certificate_key|ssl_password_file)\s+[^;]*\bdata:", re.I)
SAFE_UPSTREAM = re.compile(r"https?://(?:[a-zA-Z0-9.-]+|\[[a-fA-F0-9:]+\])(?::[0-9]+)?/?\Z")
SAFE_DOMAIN = re.compile(r"[a-zA-Z0-9][a-zA-Z0-9.-]*\.[a-zA-Z0-9-]+\Z")
# Keep existing executable modules and filesystem includes intact. The raw
# editor is for Nginx directives, not a way to deploy code or new file reads.
EDITABLE = frozenset("""
server location upstream server_name listen proxy_pass proxy_redirect proxy_http_version
proxy_set_header proxy_hide_header proxy_pass_header proxy_read_timeout proxy_send_timeout
proxy_connect_timeout proxy_buffering proxy_request_buffering proxy_buffers proxy_buffer_size
proxy_busy_buffers_size proxy_next_upstream proxy_ssl_server_name proxy_ssl_name
proxy_ssl_verify proxy_ssl_verify_depth client_max_body_size client_body_timeout
client_header_timeout send_timeout keepalive_timeout add_header add_trailer
return rewrite try_files index error_page internal expires if set break limit_except
allow deny satisfy real_ip_header real_ip_recursive set_real_ip_from
gzip gzip_types gzip_min_length gzip_vary gzip_comp_level
map default hostnames volatile split_clients
keepalive keepalive_requests keepalive_time least_conn ip_hash hash random
ssl_protocols ssl_ciphers ssl_prefer_server_ciphers ssl_session_timeout
""".split())
SUMMARY_LISTEN = re.compile(r"[a-zA-Z0-9.:[\] _-]{1,80}\Z")


def capture_nginx(*args):
    with tempfile.TemporaryFile() as stdout, tempfile.TemporaryFile() as stderr:
        result = subprocess.run([*args, "-T"], stdin=subprocess.DEVNULL, stdout=stdout,
                                stderr=stderr, timeout=10, check=False, env={**os.environ, "LC_ALL": "C"})
        if result.returncode:
            raise OperationError("nginx -T 未通过，请在宿主机修复配置后重试")
        stdout.seek(0)
        stderr.seek(0)
        data, diagnostics = stdout.read(MAX_DUMP + 1), stderr.read(MAX_FILE + 1)
        if len(data) > MAX_DUMP or len(diagnostics) > MAX_FILE:
            raise OperationError("Nginx 配置或诊断输出超过同步上限")
        return data, Counter(re.findall(rb'conflicting server name "[^"\r\n]+" on [^,\r\n]+', diagnostics))


def config_dump(*args):
    dump, conflicts = capture_nginx(*args)
    files = {}
    cursor = 0
    # Verify each frame against the file that Nginx read. A comment that
    # resembles a header inside a file must not become a second source.
    while cursor < len(dump):
        marker = MARKER.match(dump, cursor)
        if not marker:
            raise OperationError("Nginx 输出与磁盘配置不一致，请重新同步")
        path = os.fsdecode(marker[1])
        fd = os.open(path, os.O_RDONLY | os.O_NONBLOCK)
        with os.fdopen(fd, "rb") as stream:
            if not stat.S_ISREG(os.fstat(stream.fileno()).st_mode):
                raise OperationError("Nginx 配置包含非普通文件，无法同步")
            source = stream.read(MAX_DUMP + 1)
        end = marker.end() + len(source)
        if dump[marker.end():end] != source or dump[end:end + 1] != b"\n":
            raise OperationError("同步期间配置发生变化，请重试")
        files[path] = source
        cursor = end + 1
    if not files or len(files) > 600:
        raise OperationError("Nginx 配置文件为空或超过 600 个")
    return files, conflicts


def parse(text):
    """Collect directives with source offsets and block ancestry."""
    stack, nodes, pending = [], [], []
    cursor = 0
    for token in TOKEN.finditer(text):
        if cursor != token.start():
            raise ValueError("invalid token")
        cursor = token.end()
        word = token[0]
        if word.isspace() or word.startswith("#"):
            continue
        if word in (";", "{"):
            if not pending:
                raise ValueError("empty directive")
            node = (pending, tuple(stack), word == "{")
            nodes.append(node)
            if word == "{":
                stack.append(pending)
            pending = []
        elif word == "}":
            if pending or not stack:
                raise ValueError("unexpected block end")
            stack.pop()
        else:
            pending.append(token)
    if stack or pending or cursor != len(text):
        raise ValueError("incomplete config")
    return nodes


def value(token):
    return token[0].strip("\"'")


def includes(nodes):
    return [value(words[1]) for words, _, block in nodes if not block and len(words) == 2 and value(words[0]) == "include"]


def describe(nodes):
    sites, form = [], None
    for header, _, block in nodes:
        if not block or len(header) != 1 or value(header[0]) != "server":
            continue
        if len(sites) == 12:
            return sites, None
        inside = [(words, ancestry) for words, ancestry, nested in nodes if not nested and header in ancestry]
        names, listen, proxy = [], [], []
        tls = False
        for words, ancestry in inside:
            name, args = value(words[0]), [value(arg) for arg in words[1:]]
            if ancestry[-1] is header:
                if name == "server_name":
                    names.extend(args)
                elif name == "listen":
                    listen.append(" ".join(args))
                    tls = tls or "ssl" in args
                elif name == "ssl_certificate":
                    tls = True
            if name == "proxy_pass" and len(args) == 1:
                proxy.append(words[1])
        valid_names = [name for name in names if len(name) <= 253 and SAFE_DOMAIN.fullmatch(name)]
        shown_names = [name for name in names if len(name) <= 253 and re.fullmatch(r"[a-zA-Z0-9.*_-]+", name)][:6]
        upstream = value(proxy[0]) if len(proxy) == 1 and len(value(proxy[0])) <= 320 and SAFE_UPSTREAM.fullmatch(value(proxy[0])) else ""
        sites.append({"names": shown_names, "listen": [v for v in listen if SUMMARY_LISTEN.fullmatch(v)][:4], "upstream": upstream, "tls": tls})
        name_token = [words[1] for words, ancestry in inside if ancestry[-1] is header and len(words) == 2 and value(words[0]) == "server_name"]
        if len(valid_names) == len(names) == len(name_token) == 1 and upstream and not includes(nodes):
            form = (name_token[0], proxy[0])
    return sites, form if len(sites) == 1 else None


def safe_file(path):
    target = os.path.realpath(path)
    if not target.startswith("/etc/nginx/"):
        return None
    directory = os.path.dirname(target)
    while directory != "/":
        info = os.stat(directory, follow_symlinks=False)
        if info.st_uid != 0 or info.st_mode & 0o022 or not stat.S_ISDIR(info.st_mode):
            return None
        directory = os.path.dirname(directory)
    info = os.stat(target, follow_symlinks=False)
    if info.st_uid != 0 or info.st_mode & 0o022 or info.st_nlink != 1 or not stat.S_ISREG(info.st_mode):
        return None
    return target, info


def inventory(files, protected):
    rows, parsed, protected_paths = [], {}, set()
    root = next(iter(files))
    prefix = os.path.dirname(root)
    domains = [name.lower().rstrip(".") for name in protected if name]
    for path, source in files.items():
        text = source.decode("utf-8", "replace")
        if any(re.search(r"(?<![a-z0-9.-])" + re.escape(name) + r"(?![a-z0-9.-])", text.lower()) for name in domains):
            protected_paths.add(path)
        try:
            parsed[path] = parse(text)
        except ValueError:
            parsed[path] = None

    # Included snippets of a control site share its protection, even when
    # they do not repeat the protected server name themselves.
    queue = list(protected_paths)
    while queue:
        owner = queue.pop()
        for pattern in includes(parsed[owner] or []):
            paths = set(glob.glob(os.path.join(prefix, pattern))) & files.keys()
            for path in paths - protected_paths:
                protected_paths.add(path)
                queue.append(path)
    protected_targets = {os.path.realpath(path) for path in protected_paths}

    for path, source in files.items():
        reason = ""
        text = source.decode("utf-8", "replace")
        nodes = parsed[path]
        if path == root or os.path.realpath(path) in protected_targets:
            reason = "Nginx 主配置或控制入口依赖，保持只读"
        elif len(source) > MAX_FILE or "\ufffd" in text or nodes is None:
            reason = "文件过大、编码或语法结构无法在网页编辑"
        elif SENSITIVE.search(text) or "\x00" in text:
            reason = "文件包含内嵌密钥或非文本数据"
        elif source.startswith(HEADER) and FILENAME.fullmatch(os.path.basename(path)):
            try:
                managed(source, FILENAME.fullmatch(os.path.basename(path))[1])
                reason = "请在反向代理列表中编辑此 ENB 站点"
            except (OperationError, UnicodeError):
                pass
        if not reason:
            try:
                writable = safe_file(path) is not None
            except OSError:
                writable = False
            if not writable:
                reason = "文件在 /etc/nginx 之外或权限不适合网页写入"
        sites, form = describe(nodes or [])
        rows.append({"path": path, "digest": hashlib.sha256(source).hexdigest(), "sites": sites,
                     "form": bool(form) and not reason, "read_only": reason})
    return rows


def sync_result(files, protected):
    rows = inventory(files, protected)
    if len(json.dumps(rows)) > 900 * 1024:
        # Retain every file in the inventory; omit optional site summaries
        # when they would exceed the SSH response budget.
        for row in rows:
            row["sites"] = []
            row["form"] = False
    if len(json.dumps(rows)) > 900 * 1024:
        raise OperationError("Nginx 文件清单超过同步上限")
    return {"files": rows}


def guarded_directives(nodes):
    return [(tuple(tuple(value(token) for token in parent) for parent in ancestry),
             tuple(token[0] for token in words), block)
            for words, ancestry, block in nodes
            if value(words[0]) not in EDITABLE and not any(value(parent[0]) in ("map", "split_clients") for parent in ancestry)]


def replace_source(target, expected, content, info):
    directory = os.path.dirname(target)
    fd, temporary = tempfile.mkstemp(prefix=".enb-nginx-", dir=directory)
    try:
        with os.fdopen(fd, "wb") as stream:
            os.fchown(stream.fileno(), info.st_uid, info.st_gid)
            os.fchmod(stream.fileno(), stat.S_IMODE(info.st_mode))
            stream.write(content)
            stream.flush()
            os.fsync(stream.fileno())
        with open(target, "rb") as stream:
            if stream.read(MAX_FILE + 1) != expected:
                raise OperationError("配置已被其他进程修改，请重新同步")
        os.replace(temporary, target)
    finally:
        if os.path.exists(temporary):
            os.unlink(temporary)


def save_config(request, files, conflicts, row):
    if row["read_only"]:
        raise OperationError(row["read_only"])
    if not command(SYSTEMCTL, "is-active", "--quiet", "nginx.service"):
        raise OperationError("请先启动 nginx.service")
    path = row["path"]
    old = files[path]
    target, info = safe_file(path)
    text = old.decode("utf-8")
    nodes = parse(text)
    if "content" in request:
        candidate = request["content"]
    else:
        _, form = describe(nodes)
        if not row["form"] or form is None:
            raise OperationError("此文件无法安全表单化，请使用源码编辑器")
        edits = zip(form, (request["domain"], request["upstream"]))
        candidate = text
        for token, replacement in sorted(edits, key=lambda item: item[0].start(), reverse=True):
            candidate = candidate[:token.start()] + replacement + candidate[token.end():]
    raw = candidate.encode()
    if len(raw) > MAX_FILE or SENSITIVE.search(candidate) or "\x00" in candidate:
        raise OperationError("文件过大或包含无法保存的内嵌密钥")
    try:
        updated = parse(candidate)
    except ValueError:
        raise OperationError("配置语法不完整，请检查引号、分号和括号") from None
    if guarded_directives(nodes) != guarded_directives(updated):
        raise OperationError("网页可修改站点和代理指令；include、模块、证书路径及其他系统指令必须保留")
    candidate_files = {**files, path: raw}
    candidate_row = next(item for item in inventory(candidate_files, request["protected"] or []) if item["path"] == path)
    if candidate_row["read_only"]:
        raise OperationError(candidate_row["read_only"])
    if raw == old:
        return sync_result(files, request["protected"] or [])
    with tempfile.NamedTemporaryFile() as staged:
        staged.write(raw)
        staged.flush()
        # Bind over the real target only in a private mount namespace; this
        # validates relative includes and the complete host configuration.
        try:
            checked, warnings = capture_nginx("/usr/bin/unshare", "--mount", "--propagation", "private", "/bin/sh", "-c",
                                              '/usr/bin/mount --bind "$1" "$2" && shift 2 && exec "$@"',
                                              "enb", staged.name, target, NGINX)
        except (OSError, OperationError, subprocess.TimeoutExpired):
            raise OperationError("候选配置校验失败：请检查 Nginx 语法及宿主机 unshare/mount 权限，线上文件未修改") from None
        if not checked or warnings - conflicts:
            raise OperationError("候选配置产生域名冲突，未修改线上文件")
    fresh, _ = config_dump(NGINX)
    if fresh != files or os.path.realpath(path) != target:
        raise OperationError("Nginx 配置在校验期间已变化，请重新同步")
    replace_source(target, old, raw, info)
    try:
        applied, warnings = config_dump(NGINX)
        if applied.get(path) != raw or warnings - conflicts:
            raise OperationError("应用后配置不一致或产生域名冲突")
        result = sync_result(applied, request["protected"] or [])
        if not command(SYSTEMCTL, "reload", "nginx.service"):
            raise OperationError("Nginx 重载失败")
    except Exception as error:
        try:
            replace_source(target, raw, old, info)
            if not command(NGINX, "-t") or not command(SYSTEMCTL, "reload", "nginx.service"):
                raise OperationError("恢复重载失败")
        except Exception:
            raise OperationError("应用失败且无法确认恢复，请检查宿主机配置") from None
        raise OperationError("应用失败，已恢复原配置并重载 Nginx") from error
    return result


def sync_config(request):
    if os.geteuid() != 0:
        raise OperationError("同步 Nginx 配置需要 root 权限")
    action = request["action"]
    if action == "sync":
        files, _ = config_dump(NGINX)
        return sync_result(files, request["protected"] or [])
    if action == "save":
        # Let the bounded preflight/reload/rollback finish if SSH disappears.
        signal.signal(signal.SIGHUP, signal.SIG_IGN)
    if action == "read":
        files, _ = config_dump(NGINX)
        raw = files.get(request["path"])
        if raw is None or hashlib.sha256(raw).hexdigest() != request["digest"]:
            raise OperationError("配置已变化，请重新同步后打开文件")
        if len(raw) > MAX_FILE or SENSITIVE.search(raw.decode("utf-8", "replace")) or b"\x00" in raw:
            raise OperationError("此文件无法在网页显示：体积过大或含内嵌密钥")
        try:
            return {"content": raw.decode("utf-8")}
        except UnicodeError:
            raise OperationError("此文件不是 UTF-8 编码") from None
    lockdir = DIRECTORY if os.path.isdir(DIRECTORY) else "/etc/nginx"
    if os.path.realpath(lockdir) != lockdir or os.stat(lockdir).st_uid != 0 or os.stat(lockdir).st_mode & 0o022:
        raise OperationError("Nginx 配置目录权限不安全")
    with os.fdopen(os.open(os.path.join(lockdir, ".enb-proxy.lock"), os.O_RDWR | os.O_CREAT | os.O_NOFOLLOW | os.O_NONBLOCK, 0o600), "r+") as lock:
        info = os.fstat(lock.fileno())
        if not stat.S_ISREG(info.st_mode) or info.st_uid != 0 or info.st_mode & 0o022:
            raise OperationError("Nginx 站点锁文件不安全")
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        files, conflicts = config_dump(NGINX)
        rows = inventory(files, request["protected"] or [])
        row = next((item for item in rows if item["path"] == request["path"]), None)
        if row is None or row["digest"] != request["digest"]:
            raise OperationError("配置已变化，请重新同步后打开文件")
        return save_config(request, files, conflicts, row)
