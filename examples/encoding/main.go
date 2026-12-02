/*
--------------------------------
@Create 2026/12/02 15:54
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 15:54
@Description 演示 Ice Encoding 1.0 的离线编码与解码
--------------------------------
本示例不连接服务端。它在一个 Encapsulation 中写入 string、int 和
sequence<int>，输出十六进制字节，再用 Decoder 按相同顺序读取并校验。
该案例可用于理解生成代码调用的底层公开编码 API。

运行：

	go run ./examples/encoding
*/

package main

import (
	"encoding/hex"
	"fmt"
	"log"

	"github.com/Geassgo/icego/ice"
)

// main 是离线编码示例入口，任何错误都会记录并终止进程。
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// run 完成一次 Ice 1.0 Encapsulation 的编码和解码往返。
//
// 写入顺序为字符串 "IceGo"、整数 42、三个 int32 序列元素；
// 解码必须遵循相同顺序，最后调用 EndEncapsulation 检查边界。
//
// 返回值：任一写入、读取或边界检查失败时返回错误。
// 成功时打印编码版本、十六进制载荷和解码结果。
//
// 示例：
//
//	go run ./examples/encoding
func run() error {
	encoder := ice.NewEncoder(ice.Encoding10)
	if err := encoder.StartEncapsulation(ice.Encoding10); err != nil {
		return fmt.Errorf("start encapsulation: %w", err)
	}
	if err := encoder.WriteString("IceGo"); err != nil {
		return fmt.Errorf("write name: %w", err)
	}
	if err := encoder.WriteInt(42); err != nil {
		return fmt.Errorf("write answer: %w", err)
	}
	if err := encoder.WriteSize(3); err != nil {
		return fmt.Errorf("write sequence size: %w", err)
	}
	for _, value := range []int32{2, 4, 8} {
		if err := encoder.WriteInt(value); err != nil {
			return fmt.Errorf("write sequence element: %w", err)
		}
	}
	if err := encoder.EndEncapsulation(); err != nil {
		return fmt.Errorf("end encapsulation: %w", err)
	}

	// 复制结果，避免后续复用 Encoder 时改变待解码数据。
	data := append([]byte(nil), encoder.Bytes()...)
	decoder := ice.NewDecoder(data, ice.Encoding10)
	version, err := decoder.StartEncapsulation()
	if err != nil {
		return fmt.Errorf("read encapsulation: %w", err)
	}
	name, err := decoder.ReadString()
	if err != nil {
		return fmt.Errorf("read name: %w", err)
	}
	answer, err := decoder.ReadInt()
	if err != nil {
		return fmt.Errorf("read answer: %w", err)
	}
	count, err := decoder.ReadSequenceSize()
	if err != nil {
		return fmt.Errorf("read sequence size: %w", err)
	}
	numbers := make([]int32, count)
	for i := range numbers {
		if numbers[i], err = decoder.ReadInt(); err != nil {
			return fmt.Errorf("read sequence element %d: %w", i, err)
		}
	}
	if err := decoder.EndEncapsulation(); err != nil {
		return fmt.Errorf("finish encapsulation: %w", err)
	}
	if decoder.Remaining() != 0 {
		return fmt.Errorf("unexpected trailing bytes: %d", decoder.Remaining())
	}

	fmt.Printf("encoding: %s\n", version)
	fmt.Printf("payload: %s\n", hex.EncodeToString(data))
	fmt.Printf("name: %s\nanswer: %d\nnumbers: %v\n", name, answer, numbers)
	return nil
}
