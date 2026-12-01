"""
IceGo M1 互操作服务端（官方 ZeroC Ice for Python）。

用法：
    slice2py ..\\slice\\Demo.ice --output-dir .
    python server.py

默认监听 tcp -h 127.0.0.1 -p 10000，可通过环境变量覆盖：
    ICE_INTEROP_ENDPOINT="tcp -h 127.0.0.1 -p 20000"

注意：这里刻意不设置 Ice.Default.EncodingVersion，
这样 Ice 3.7/3.8 会用默认的 1.1 发送 ValidateConnection 头，
用于验证客户端能接受 1.x 头、同时以 1.0 编码收发请求与回复。
"""

import os
import sys

import Ice
import Demo


class GreeterI(Demo.Greeter):
    """Greeter 的最小实现。"""

    def greet(self, name, current=None):
        return "Hello, %s!" % name

    def add(self, a, b, current=None):
        return a + b

    def notify(self, message, current=None):
        print("notify: %s" % message, flush=True)


class EchoI(Ice.Blobject):
    """Blobject 服务，用于验证客户端的 ice_invoke 泛化调用。

    ice_invoke 只对 Blobject servant 生效；普通生成的 servant 会返回
    OperationNotExistException。

    ice_invoke 的结果是 (ByteSeq outParams, bool ok)，这里的 outParams 是一个
    encoding 1.0 的空 Encapsulation（06 00 00 00 01 00），ok 为 true。
    """

    # int32 size=14 | 1.0 | ByteSeq size=6 | 空 encapsulation | true
    OUT_ENCAPS = bytes([0x0E, 0x00, 0x00, 0x00, 0x01, 0x00,
                        0x06, 0x06, 0x00, 0x00, 0x00, 0x01, 0x00,
                        0x01])

    def ice_invoke(self, inEncaps, current=None):
        return (True, self.OUT_ENCAPS)


def main():
    endpoint = os.environ.get("ICE_INTEROP_ENDPOINT", "tcp -h 127.0.0.1 -p 10000")
    with Ice.initialize(sys.argv) as communicator:
        adapter = communicator.createObjectAdapterWithEndpoints("DemoAdapter", endpoint)
        adapter.add(GreeterI(), Ice.stringToIdentity("greeter"))
        adapter.add(EchoI(), Ice.stringToIdentity("blob"))
        adapter.activate()
        print("interop server listening on %s" % endpoint, flush=True)
        communicator.waitForShutdown()


if __name__ == "__main__":
    main()
