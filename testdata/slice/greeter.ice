// IceGo M2 代码生成样例：基础类型 + 类型化 Proxy。
module Demo
{
    struct Point
    {
        int x;
        int y;
    };

    enum Color { Red, Green, Blue };

    exception GreetError
    {
        string reason;
    };

    interface Greeter
    {
        string greet(string name) throws GreetError;
        void ping();
    };
};
