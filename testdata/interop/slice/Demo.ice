// IceGo M1 互操作测试 Slice。
// 只使用 Ice 3.4 已支持的语法，输出编码固定为 1.0。
module Demo
{
    interface Greeter
    {
        // 返回 "Hello, <name>!"，验证字符串参数与返回值编解码。
        string greet(string name);

        // 返回两数之和，验证 int 参数与返回值编解码。
        int add(int a, int b);

        // oneway 操作：验证 requestId=0 且服务端不回复。
        ["oneway"] void notify(string message);
    };
};
