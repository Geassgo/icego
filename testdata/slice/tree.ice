// IceGo M3 代码生成样例：class 对象图 + Proxy 参数/返回值。
module Tree
{
    class Node
    {
        string name;
        Node left;
        Node right;
    };

    class WeightedNode extends Node
    {
        int weight;
    };

    interface Walker
    {
        Node root(Node start);
        void setPeer(Walker peer);
        Walker peer();
        void setNode(Node node);
    };
};
