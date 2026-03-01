package chineselearningsequence

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"os"
	"sort"
	"strconv"
)

// ---------------- 数据结构定义 ----------------

type Component struct {
	ID string `json:"id"`
}

type CharRecipe struct {
	TargetChar string      `json:"target_char"`
	Radicals   []Component `json:"radicals"`
}

type Act struct {
	ActID       int          `json:"act_id"`
	Chars       []string     `json:"chars"`
	CharRecipes []CharRecipe `json:"char_recipes"` // 保持和你贴出的 JSON 键名一致
}

// ---------------- 辅助：拆解字典解析 ----------------

// 清理拆字字符串，精准猎杀全角/半角问号和控制符
func cleanIDS(decomp string) []string {
	var parts []string
	for _, r := range decomp {
		// 【关键修复】：明确剔除半角 '?' 和全角 '？'
		if r == '?' || r == '？' {
			continue
		}
		// 过滤结构符 (U+2FF0-U+2FFF), 空格, 以及基础非汉字字符
		if (r >= 0x2FF0 && r <= 0x2FFF) || r == ' ' || r < 0x4E00 {
			// 保留基本的部首区 (U+2F00-U+2FDF)
			if r >= 0x2F00 && r <= 0x2FDF {
				parts = append(parts, string(r))
			}
			continue
		}
		// 过滤全角标点符号区 (0xFF00 及以上)，防止其他幽灵标点
		if r >= 0xFF00 {
			continue
		}
		parts = append(parts, string(r))
	}
	return parts
}

// 加载字典并进行物理合成降级判断
func loadDictionaryMap() (map[string][]string, error) {
	file, err := os.Open("cache_dictionary.txt")
	if err != nil {
		return nil, err
	}
	defer file.Close()

	dict := make(map[string][]string)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var entry struct {
			Character     string `json:"character"`
			Decomposition string `json:"decomposition"`
		}
		if err := json.Unmarshal([]byte(scanner.Text()), &entry); err == nil && entry.Decomposition != "" {
			comps := cleanIDS(entry.Decomposition)
			var filtered []string
			for _, c := range comps {
				// 屏蔽自引用的死循环
				if c != entry.Character {
					filtered = append(filtered, c)
				}
			}

			// 【引擎兼容护城河】
			// 如果去掉了 "？" 之后，剩下的组件不到 2 个（比如只剩 1 个）
			// 把它置空，后续将其当作“不可拆解”的独体字处理，保证前端沙盒不会因为缺件卡死
			if len(filtered) < 2 {
				dict[entry.Character] = []string{}
			} else {
				dict[entry.Character] = filtered
			}
		}
	}
	return dict, nil
}

// ---------------- 核心算法 ----------------

func GenCoursesWithDecomposition() {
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

	// 2. 加载带强力过滤的拆字字典
	dict, err := loadDictionaryMap()
	if err != nil {
		fmt.Println("加载 cache_dictionary.txt 失败:", err)
		return
	}

	// 3. 将 Map 转换为有序的 Slice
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

	var batches [][]string
	for i := 0; i < len(orderedChars); i += 3 {
		end := i + 3
		if end > len(orderedChars) {
			break
		}
		batches = append(batches, orderedChars[i:end])
	}

	// 构造配方：无法拆出 ≥2 个部件的，直接自身化为 1 个完整图腾部件
	buildRecipes := func(chars []string) []CharRecipe {
		var recipes []CharRecipe
		for _, char := range chars {
			recipe := CharRecipe{
				TargetChar: char,
				Radicals:   make([]Component, 0),
			}

			comps, exists := dict[char]
			if !exists || len(comps) == 0 {
				recipe.Radicals = append(recipe.Radicals, Component{ID: char})
			} else {
				for _, comp := range comps {
					recipe.Radicals = append(recipe.Radicals, Component{ID: comp})
				}
			}
			recipes = append(recipes, recipe)
		}
		return recipes
	}

	// 4. 开始打包多幕剧本
	var curriculum []Lesson
	totalLessons := len(batches) - 3

	for i := 0; i < totalLessons; i++ {
		lesson := Lesson{
			LessonID: i + 1,
			Acts:     make([]Act, 0),
		}

		batchD := batches[i]
		batchC := batches[i+1]
		batchB := batches[i+2]
		batchA := batches[i+3]

		act1Chars := []string{batchA[0], batchB[0], batchC[0]}
		lesson.Acts = append(lesson.Acts, Act{ActID: 1, Chars: act1Chars, CharRecipes: buildRecipes(act1Chars)})

		act2Chars := []string{batchA[1], batchB[1], batchD[0]}
		lesson.Acts = append(lesson.Acts, Act{ActID: 2, Chars: act2Chars, CharRecipes: buildRecipes(act2Chars)})

		act3Chars := []string{batchA[2], batchC[1], batchD[1]}
		lesson.Acts = append(lesson.Acts, Act{ActID: 3, Chars: act3Chars, CharRecipes: buildRecipes(act3Chars)})

		act4Chars := []string{batchB[2], batchC[2], batchD[2]}
		lesson.Acts = append(lesson.Acts, Act{ActID: 4, Chars: act4Chars, CharRecipes: buildRecipes(act4Chars)})

		curriculum = append(curriculum, lesson)
	}

	// 5. 导出 JSON
	outputFile, _ := os.Create("curriculum_with_decomposition.json")
	defer outputFile.Close()

	encoder := json.NewEncoder(outputFile)
	encoder.SetIndent("", "  ")
	encoder.Encode(curriculum)

	fmt.Printf("🎉 课程生成完毕！已彻底清理 '？' 并做好物理降级兼容。\n")
}
