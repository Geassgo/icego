// IceGo M2 代码生成样例：sequence / dictionary / 继承异常 / out 参数。
module TypesDemo
{
    sequence<int> IntSeq;
    dictionary<string, int> StringIntMap;

    struct Point
    {
        double x;
        double y;
    };

    enum Status { Active, Inactive = 5, Closed };

    exception NotFound
    {
        string reason;
    };

    exception Timeout extends NotFound
    {
        int retryCount;
    };

    interface Store
    {
        void put(string key, Point value);
        Point get(string key) throws NotFound;
        void split(IntSeq input, out IntSeq left, out IntSeq right);
        idempotent bool ping();
    };
};
