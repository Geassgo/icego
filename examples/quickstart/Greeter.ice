// IceGo 快速开始示例：与 testdata/interop/slice/Demo.ice 中的 Greeter 兼容。
module Demo
{
    interface Greeter
    {
        // 返回问候字符串。
        string greet(string name);

        // 返回两个整数之和。
        int add(int a, int b);

        // 发送一条不等待处理结果的通知。
        ["oneway"] void notify(string message);
    };
};
