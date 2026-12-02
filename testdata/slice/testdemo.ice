// IceGo Slice 3.4 综合测试样例
// 覆盖：module, enum, struct, exception, interface, class, const,
//       sequence, dictionary, extends, throws, oneway, metadata
module TestDemo
{
    enum Color
    {
        Red,
        Green = 2,
        Blue
    };

    struct Point
    {
        double x;
        double y;
    };

    exception NotFoundException
    {
        string reason;
    };

    exception ItemNotFoundException extends NotFoundException
    {
        string itemName;
    };

    const int MAX_RETRIES = 3;

    struct Node
    {
        string name;
        sequence<Node> children;
        dictionary<string, Point> locations;
    };

    interface Greeter
    {
        string greet(string name);

        ["oneway"]
        void notify(string message);

        idempotent bool ping();

        void setPoint(string id, Point p) throws ItemNotFoundException;
    };

    class NodeImpl
    {
        string label;
    };
};
