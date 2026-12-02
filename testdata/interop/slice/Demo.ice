// IceGo 互操作测试 Slice。
// 只使用 Ice 3.4 已支持的语法，输出编码固定为 1.0。
module Demo
{
    // 用户异常一：验证 Ice 1.0 单层异常线格式。
    exception GreetError
    {
        string reason;
    };

    // 用户异常二：验证 derived → base 逐层 slice 的多级异常线格式。
    exception FatalError extends GreetError
    {
        int code;
    };

    // class：验证对象图引用编码（含自引用与空引用）。
    class Node
    {
        string name;
        Node left;
        Node right;
    };

    interface Greeter
    {
        // 返回 "Hello, <name>!"，验证字符串参数与返回值编解码。
        string greet(string name);

        // 返回两数之和，验证 int 参数与返回值编解码。
        int add(int a, int b);

        // oneway 操作：验证 requestId=0 且服务端不回复。
        ["oneway"] void notify(string message);

        // 抛出单层用户异常。
        void fail(string reason) throws GreetError;

        // 抛出多级用户异常（FatalError extends GreetError）。
        void fatal(string reason, int code) throws FatalError;

        // class 参数与返回值往返。
        Node echoNode(Node node);

        // 返回指向自身的 Proxy，验证 Proxy 参数的 1.0 编解码。
        Greeter* self();
    };
};
