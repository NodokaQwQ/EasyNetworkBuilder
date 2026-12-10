"""Manage only ENB-generated vhosts in the APT Nginx conf.d directory."""
import fcntl
import hashlib
import json
import os
import re
import stat
import subprocess
import sys
import tempfile


DIRECTORY = "/etc/nginx/conf.d"
NGINX = "/usr/sbin/nginx"
SYSTEMCTL = "/usr/bin/systemctl"
HEADER = b"# Managed by ENB reverse proxy v1\n"
FILENAME = re.compile(r"enb-proxy-([a-z0-9.-]{1,253})\.conf\Z")


class OperationError(Exception):
    pass


def read_site(path):
    try:
        fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    except FileNotFoundError:
        return None
    with os.fdopen(fd, "rb") as stream:
        info = os.fstat(stream.fileno())
        if not stat.S_ISREG(info.st_mode) or info.st_uid != 0 or info.st_mode & 0o022 or info.st_size > 8192:
            raise OperationError("站点文件不是可管理的 ENB 配置")
        return stream.read(8193)


def managed(data, domain):
    if data is None or not data.startswith(HEADER + f"# Domain: {domain}\n# Upstream: ".encode()):
        raise OperationError("站点文件不是可管理的 ENB 配置")
    fields = data.split(b"\n", 7)
    if len(fields) != 8 or fields[6] != b"# SHA256: " + hashlib.sha256(fields[7]).hexdigest().encode():
        raise OperationError("站点文件已在 ENB 外修改")
    prefixes = (b"# Upstream: ", b"# TLS: ", b"# Certificate ID: ", b"# Bundle: ")
    if not all(field.startswith(prefix) for field, prefix in zip(fields[2:6], prefixes)):
        raise OperationError("站点证书信息无效")
    upstream, tls, cert_id, bundle = (field[len(prefix):].decode("ascii") for field, prefix in zip(fields[2:6], prefixes))
    if tls not in ("off", "library", "upload") or (tls != "off" and not re.fullmatch(r"[a-z2-7]{26}", bundle)):
        raise OperationError("站点证书信息无效")
    return {"domain": domain, "upstream": upstream, "tls": tls, "cert_id": cert_id,
            "digest": hashlib.sha256(data).hexdigest()}, bundle


def sites():
    result = []
    for filename in sorted(os.listdir(DIRECTORY)):
        match = FILENAME.fullmatch(filename)
        if match is None:
            continue
        try:
            result.append(managed(read_site(os.path.join(DIRECTORY, filename)), match[1])[0])
        except (OperationError, OSError, UnicodeError):
            continue
        if len(result) > 100:
            raise OperationError("此宿主机的 ENB 站点超过 100 个，请通过 SSH 核对配置")
    return result


def install_file(path, content, create=False):
    fd, temporary = tempfile.mkstemp(prefix=".enb-proxy-", dir=DIRECTORY)
    try:
        with os.fdopen(fd, "wb") as stream:
            os.fchmod(stream.fileno(), 0o644)
            stream.write(content)
            stream.flush()
            os.fsync(stream.fileno())
        if create:
            os.link(temporary, path)
        else:
            os.replace(temporary, path)
    finally:
        if os.path.exists(temporary):
            os.unlink(temporary)


def cert_root():
    root = os.path.join(DIRECTORY, ".enb-proxy-certs")
    os.makedirs(root, mode=0o700, exist_ok=True)
    info = os.stat(root, follow_symlinks=False)
    if not stat.S_ISDIR(info.st_mode) or info.st_uid != 0 or info.st_mode & 0o077:
        raise OperationError("证书目录权限不安全")
    return root


def remove_bundle(bundle):
    if not re.fullmatch(r"[a-z2-7]{26}", bundle):
        return
    directory = os.path.join(cert_root(), bundle)
    if os.path.realpath(directory) != directory:
        return
    for name in ("fullchain.pem", "privkey.pem"):
        try:
            os.unlink(os.path.join(directory, name))
        except FileNotFoundError:
            pass
    os.rmdir(directory)


def write_bundle(bundle, pem):
    if not re.fullmatch(r"[a-z2-7]{26}", bundle):
        raise OperationError("证书目录名称无效")
    directory = os.path.join(cert_root(), bundle)
    os.mkdir(directory, 0o700)
    try:
        for name, value in (("fullchain.pem", pem["chain"]), ("privkey.pem", pem["key"])):
            fd = os.open(os.path.join(directory, name), os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
            with os.fdopen(fd, "wb") as stream:
                stream.write(value.encode("ascii"))
                stream.flush()
                os.fsync(stream.fileno())
    except Exception:
        remove_bundle(bundle)
        raise


def command(*args):
    return subprocess.run(args, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                          stderr=subprocess.DEVNULL, timeout=8, check=False).returncode == 0


def check_config(path=None, domain=None):
    if path is None:
        if not command(NGINX, "-t"):
            raise OperationError("当前 Nginx 配置未通过 nginx -t")
        return
    # A duplicate server_name is only a warning in Nginx. Also check that
    # this distro's main configuration actually includes our new file.
    with tempfile.TemporaryFile() as output, tempfile.TemporaryFile() as diagnostics:
        checked = subprocess.run([NGINX, "-T"], stdin=subprocess.DEVNULL, stdout=output,
                                 stderr=diagnostics, timeout=8, check=False, env={**os.environ, "LC_ALL": "C"})
        if checked.returncode:
            raise OperationError("新配置未通过 nginx 校验")
        diagnostics.seek(0)
        limit = 1024 * 1024
        for line in diagnostics:
            if diagnostics.tell() > limit:
                raise OperationError("Nginx 校验输出过长")
            if b'conflicting server name "' + domain.encode() + b'"' in line.lower():
                raise OperationError("该域名已存在于其他 Nginx 站点配置")
        output.seek(0)
        marker = f"# configuration file {path}:\n".encode()
        for line in output:
            if output.tell() > 8 * limit:
                break
            if line == marker:
                return
        raise OperationError("当前 Nginx 配置未加载该 conf.d 文件")


def change(request):
    action, site = request["action"], request["site"]
    domain = site["domain"]
    filename = "enb-proxy-" + domain + ".conf"
    if not FILENAME.fullmatch(filename) or len(os.fsencode(filename)) > 255:
        raise OperationError("站点域名过长或无效")
    if os.geteuid() != 0:
        raise OperationError("配置反向代理需要 root 权限")
    lockpath = os.path.join(DIRECTORY, ".enb-proxy.lock")
    with os.fdopen(os.open(lockpath, os.O_RDWR | os.O_CREAT | os.O_NOFOLLOW | os.O_NONBLOCK, 0o600), "r+") as lock:
        lockinfo = os.fstat(lock.fileno())
        if not stat.S_ISREG(lockinfo.st_mode) or lockinfo.st_uid != 0 or lockinfo.st_mode & 0o022:
            raise OperationError("Nginx 站点锁文件不安全")
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        if not command(SYSTEMCTL, "is-active", "--quiet", "nginx.service"):
            raise OperationError("请先启动 nginx.service")
        path = os.path.join(DIRECTORY, filename)
        old = read_site(path)
        old_bundle = ""
        if site.get("digest"):
            previous, old_bundle = managed(old, domain)
            if previous["digest"] != site["digest"]:
                raise OperationError("站点配置已变化，请刷新后重试")
        elif old is not None:
            raise OperationError("站点配置已存在，请刷新后编辑")
        elif action == "proxy-remove":
            raise OperationError("站点配置已不存在")
        elif len(sites()) >= 100:
            raise OperationError("单台宿主机最多管理 100 个反向代理站点")
        check_config()
        if read_site(path) != old:
            raise OperationError("站点配置已变化，请刷新后重试")
        candidate = None if action == "proxy-remove" else request["config"].encode("ascii")
        bundle = request.get("bundle", "")
        if bundle:
            write_bundle(bundle, request["pem"])
        changed = False
        try:
            if candidate is None:
                os.unlink(path)
            else:
                install_file(path, candidate, create=old is None)
            changed = True
            if candidate is None:
                check_config()
            else:
                check_config(path, domain)
            if not command(SYSTEMCTL, "reload", "nginx.service"):
                raise OperationError("Nginx 重载失败")
        except Exception as original:
            try:
                if changed:
                    if read_site(path) != candidate:
                        raise OperationError("配置已被其他进程修改")
                    if old is None:
                        os.unlink(path)
                    else:
                        install_file(path, old, create=candidate is None)
                    if not command(NGINX, "-t") or not command(SYSTEMCTL, "reload", "nginx.service"):
                        raise OperationError("恢复重载失败")
                if bundle:
                    remove_bundle(bundle)
            except Exception:
                raise OperationError("应用失败，且无法确认已恢复，请检查宿主机配置和 nginx.service") from None
            message = str(original) if isinstance(original, OperationError) else "应用超时或失败"
            raise OperationError(message + "；已恢复之前的站点配置") from None
        result = {"sites": sites()}
        if old_bundle:
            try:
                remove_bundle(old_bundle)
            except (OSError, OperationError):
                result["warning"] = "配置已应用，但旧证书文件未能清理，请检查宿主机的证书目录"
        return result


def main(request):
    if request["action"] in ("sync", "read", "save"):
        return sync_config(request)
    if not os.path.isfile(NGINX):
        raise OperationError("请先在宿主机安装 Nginx")
    info = os.stat(DIRECTORY, follow_symlinks=False)
    if os.path.realpath(DIRECTORY) != DIRECTORY or not stat.S_ISDIR(info.st_mode) or info.st_uid != 0 or info.st_mode & 0o022:
        raise OperationError("宿主机 Nginx conf.d 目录不可用或权限不安全")
    if request["action"] == "proxy-list":
        return {"sites": sites()}
    if request["action"] not in ("proxy-save", "proxy-remove"):
        raise OperationError("不支持的反向代理操作")
    return change(request)


def serve():
    try:
        print(json.dumps(main(json.load(sys.stdin))))
    except OperationError as error:
        print(json.dumps({"error": str(error)}))
    except BlockingIOError:
        print(json.dumps({"error": "此宿主机有反向代理操作正在执行"}))
    except Exception:
        print(json.dumps({"error": "无法完成反向代理操作，请检查宿主机的 Nginx 和 conf.d 目录"}))
