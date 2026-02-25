package chineselearningsequence

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"os"
	"sort"
	"strconv"
)

// ---------------- 数据结构定义 ----------------

// Act 代表一个微情境（一幕），固定 3 个完全不同的字
type Act struct {
	ActID int      `json:"act_id"`
	Chars []string `json:"chars"` // 直接用数组存放 3 个角色，更简洁
}

// Lesson 代表一课，包含 4 幕起承转合
type Lesson struct {
	LessonID int   `json:"lesson_id"`
	Acts     []Act `json:"acts"`
}

// ---------------- 核心算法 ----------------

func GenCourses() {
	// 1. 读取依赖序字表
	file, err := os.Open("learning_sequence.json")
	if err != nil {
		fmt.Println("读取 learning_sequence.json 失败:", err)
		return
	}
	defer file.Close()

	bytes, _ := ioutil.ReadAll(file)
	var rawData map[string]string
	json.Unmarshal(bytes, &rawData)

	// 2. 将 Map 转换为有序的 Slice (保证绝对的拓扑依赖序)
	var keys []int
	for k := range rawData {
		num, _ := strconv.Atoi(k)
		keys = append(keys, num)
	}
	sort.Ints(keys)

	var orderedChars []string
	for _, k := range keys {
		orderedChars = append(orderedChars, rawData[strconv.Itoa(k)])
	}

	// 3. 将文字按照 3 个一组切分为 Batches
	var batches [][]string
	for i := 0; i < len(orderedChars); i += 3 {
		end := i + 3
		if end > len(orderedChars) {
			break // 丢弃最后不够 3 个字的尾巴，保证矩阵完整
		}
		batches = append(batches, orderedChars[i:end])
	}

	// 4. 开始滑动窗口打包课程
	var curriculum []Lesson
	// 需要 4 个 batch 才能凑齐一节课 (ABCD)
	totalLessons := len(batches) - 3

	for i := 0; i < totalLessons; i++ {
		lesson := Lesson{
			LessonID: i + 1,
			Acts:     make([]Act, 0),
		}

		// 获取当前课的 4 个生命周期批次
		batchD := batches[i]   // 最老的字 (第4次曝光)
		batchC := batches[i+1] // 老字 (第3次曝光)
		batchB := batches[i+2] // 熟字 (第2次曝光)
		batchA := batches[i+3] // 新字 (第1次曝光)

		// 交叉授粉矩阵：将 12 个字无碰撞地打散到 4 幕中
		lesson.Acts = append(lesson.Acts, Act{
			ActID: 1,
			Chars: []string{batchA[0], batchB[0], batchC[0]},
		})
		lesson.Acts = append(lesson.Acts, Act{
			ActID: 2,
			Chars: []string{batchA[1], batchB[1], batchD[0]},
		})
		lesson.Acts = append(lesson.Acts, Act{
			ActID: 3,
			Chars: []string{batchA[2], batchC[1], batchD[1]},
		})
		lesson.Acts = append(lesson.Acts, Act{
			ActID: 4,
			Chars: []string{batchB[2], batchC[2], batchD[2]},
		})

		curriculum = append(curriculum, lesson)
	}

	// 5. 导出为格式化的 JSON
	outputFile, _ := os.Create("curriculum.json")
	defer outputFile.Close()

	encoder := json.NewEncoder(outputFile)
	encoder.SetIndent("", "  ")
	encoder.Encode(curriculum)

	fmt.Printf("🎉 课程切分大功告成！完美解决同字冲突，移除了冗余的 finale_chars。\n")
	fmt.Printf("共生成 %d 课，请查看 curriculum.json\n", totalLessons)
}
