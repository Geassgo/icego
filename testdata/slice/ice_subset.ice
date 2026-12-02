// Ice 3.4 官方 Ice.ice 的核心子集，用于验证语法边界与生成代码可编译。
//
// 覆盖：
//   - sequence / dictionary / exception 继承；
//   - local interface、local class 及其警告；
//   - 接口 Proxy 类型后缀 `*`；
//   - abstract class；
//   - idempotent 操作。
module Ice
{
    sequence<byte> ByteSeq;
    dictionary<string, string> Context;

    exception LocalException
    {
        string reason;
    };

    exception UnknownLocalException extends LocalException
    {
    };

    exception UserException
    {
        string reason;
    };

    abstract class Value
    {
    };

    local class LocalObject
    {
        int id;
    };

    local interface Logger
    {
        void print(string message);
        void trace(string category, string message);
    };

    local interface Communicator
    {
        void destroy();
        void setLogger(Logger* logger);
    };

    interface Object
    {
        idempotent void ice_ping();
        idempotent bool ice_isA(string id);
    };

    interface Router
    {
        Object* getClientProxy() throws UserException;
    };
};
