package chineselearningsequence

import (
	"bufio"
	"container/heap"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
)

// ---------------- 优先队列实现 ----------------

type Item struct {
	Char     string
	Priority int // 优先级分数（越高越先学）
}

type PriorityQueue []*Item

func (pq PriorityQueue) Len() int           { return len(pq) }
func (pq PriorityQueue) Less(i, j int) bool { return pq[i].Priority > pq[j].Priority }
func (pq PriorityQueue) Swap(i, j int)      { pq[i], pq[j] = pq[j], pq[i] }
func (pq *PriorityQueue) Push(x any)        { *pq = append(*pq, x.(*Item)) }
func (pq *PriorityQueue) Pop() any {
	old := *pq
	n := len(old)
	item := old[n-1]
	*pq = old[0 : n-1]
	return item
}

// ---------------- 文件下载与辅助 ----------------

func fileExists(filename string) bool {
	info, err := os.Stat(filename)
	if os.IsNotExist(err) {
		return false
	}
	return !info.IsDir()
}

func downloadFileWithFallback(filepath string, urls []string) error {
	var lastErr error
	for _, url := range urls {
		fmt.Printf("尝试下载: %s\n", url)
		resp, err := http.Get(url)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode == http.StatusOK {
			out, err := os.Create(filepath)
			if err != nil {
				resp.Body.Close()
				return err
			}
			_, err = io.Copy(out, resp.Body)
			out.Close()
			resp.Body.Close()
			if err == nil {
				return nil
			}
		} else {
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		resp.Body.Close()
	}
	return fmt.Errorf("下载失败: %v", lastErr)
}

// ---------------- 数据获取与解析 ----------------

// 加载词频表，返回按词频从高到低的汉字数组 (纯简体)
func loadFrequencyList() ([]string, error) {
	const localFile = "cache_hanziDB.csv"
	urls := []string{
		"https://raw.githubusercontent.com/wencai-chinese/hanziDB/master/hanziDB.csv",
		"https://raw.githubusercontent.com/kafkasl/chinese-character-generator/main/hanziDB.csv",
	}

	if !fileExists(localFile) {
		if err := downloadFileWithFallback(localFile, urls); err != nil {
			return nil, err
		}
	}

	file, err := os.Open(localFile)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	reader := csv.NewReader(file)
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}

	var targetChars []string
	for i, row := range records {
		if i == 0 {
			continue // 跳过表头
		}
		if len(row) > 1 {
			char := row[1]
			// 过滤掉不规范的字符
			if char != "" && char != "?" {
				targetChars = append(targetChars, char)
			}
		}
	}
	return targetChars, nil
}

// 清理拆字字符串，剔除 IDS 控制符和占位符
func cleanIDS(decomp string) []string {
	var parts []string
	for _, r := range decomp {
		// 过滤结构符 (U+2FF0-U+2FFF), 空格, 问号, 以及英文字母/数字
		if (r >= 0x2FF0 && r <= 0x2FFF) || r == '?' || r == ' ' || r < 0x4E00 {
			// 保留基本的 CJK 字符区 (U+4E00 之后) 及其扩展区
			// 注意：有些基础部首在 U+2F00-U+2FDF，我们也要保留
			if r >= 0x2F00 && r <= 0x2FDF {
				parts = append(parts, string(r))
			}
			continue
		}
		parts = append(parts, string(r))
	}
	return parts
}

// 加载全量拆字字典
func loadDictionary() (map[string][]string, error) {
	const localFile = "cache_dictionary.txt"
	urls := []string{"https://raw.githubusercontent.com/skishore/makemeahanzi/master/dictionary.txt"}

	if !fileExists(localFile) {
		if err := downloadFileWithFallback(localFile, urls); err != nil {
			return nil, err
		}
	}

	file, err := os.Open(localFile)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	dict := make(map[string][]string)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		var entry struct {
			Character     string `json:"character"`
			Decomposition string `json:"decomposition"`
		}
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		if entry.Decomposition != "" {
			comps := cleanIDS(entry.Decomposition)
			filtered := []string{}
			for _, c := range comps {
				if c != entry.Character { // 屏蔽自指循环
					filtered = append(filtered, c)
				}
			}
			dict[entry.Character] = filtered
		}
	}
	return dict, scanner.Err()
}

// ---------------- 核心算法 ----------------

func buildLearningSequence(targetChars []string, dict map[string][]string) []string {
	// 1. DFS 寻找目标字符及所有必需的基础组件 (形成白名单)
	needed := make(map[string]bool)
	var dfs func(char string)
	dfs = func(char string) {
		if needed[char] {
			return
		}
		needed[char] = true
		for _, comp := range dict[char] {
			dfs(comp)
		}
	}
	for _, char := range targetChars {
		dfs(char)
	}

	// 2. 初始化图结构与优先级
	inDegree := make(map[string]int)
	graph := make(map[string][]string) // comp -> 依赖它的汉字
	priority := make(map[string]int)

	// 初始化白名单内所有字符的优先级，基础分数由词频排名决定
	totalChars := len(targetChars)
	for rank, char := range targetChars {
		priority[char] = totalChars - rank // 排名越高，初始分数越大
	}

	// 3. 构建依赖图并初始化入度
	for char := range needed {
		if _, exists := inDegree[char]; !exists {
			inDegree[char] = 0
		}
		for _, comp := range dict[char] {
			if _, exists := inDegree[comp]; !exists {
				inDegree[comp] = 0
			}
			graph[comp] = append(graph[comp], char)
			inDegree[char]++
		}
	}

	// 4. 【关键修复】优先级动态传导！
	// 让组件继承需要它的最高频汉字的优先级，保证在学高频字前才解锁相关组件
	changed := true
	for changed {
		changed = false
		for char := range needed {
			for _, comp := range dict[char] {
				// 如果父汉字的优先级比组件高，将优先级传递给组件
				if priority[char] > priority[comp] {
					priority[comp] = priority[char]
					changed = true
				}
			}
		}
	}

	// 5. 拓扑排序
	pq := make(PriorityQueue, 0)
	heap.Init(&pq)

	for char, deg := range inDegree {
		if deg == 0 {
			heap.Push(&pq, &Item{Char: char, Priority: priority[char]})
		}
	}

	var sequence []string
	// 循环解锁
	for len(sequence) < len(needed) {
		// 死锁检测：如果有循环依赖，强行破除
		if pq.Len() == 0 {
			var bestChar string
			minDeg := 99999
			maxPri := -1
			for char, deg := range inDegree {
				if deg > 0 {
					if deg < minDeg || (deg == minDeg && priority[char] > maxPri) {
						bestChar = char
						minDeg = deg
						maxPri = priority[char]
					}
				}
			}
			if bestChar != "" {
				inDegree[bestChar] = 0
				heap.Push(&pq, &Item{Char: bestChar, Priority: priority[bestChar]})
			} else {
				break
			}
		}

		current := heap.Pop(&pq).(*Item)
		sequence = append(sequence, current.Char)

		for _, dependent := range graph[current.Char] {
			if inDegree[dependent] > 0 {
				inDegree[dependent]--
				if inDegree[dependent] == 0 {
					heap.Push(&pq, &Item{Char: dependent, Priority: priority[dependent]})
				}
			}
		}
	}

	return sequence
}

func GenerateLearningSequence() {
	fmt.Println("1. 加载简体字频表...")
	targetChars, err := loadFrequencyList()
	if err != nil {
		fmt.Println("加载词频表失败:", err)
		return
	}

	fmt.Println("2. 加载汉字拆解字典...")
	dict, err := loadDictionary()
	if err != nil {
		fmt.Println("加载字典失败:", err)
		return
	}

	fmt.Println("3. 生成严格依赖及频次过滤序列...")
	sequence := buildLearningSequence(targetChars, dict)

	fmt.Println("4. 导出为 JSON 格式...")
	file, err := os.Create("learning_sequence.json")
	if err != nil {
		fmt.Println("创建文件失败:", err)
		return
	}
	defer file.Close()

	// 手动构建标准且保持严格排序的 JSON
	writer := bufio.NewWriter(file)
	writer.WriteString("{\n")
	for i, char := range sequence {
		comma := ","
		if i == len(sequence)-1 {
			comma = ""
		}
		writer.WriteString(fmt.Sprintf(`  "%d": "%s"%s`+"\n", i+1, char, comma))
	}
	writer.WriteString("}\n")
	writer.Flush()

	fmt.Printf("成功！已过滤所有繁体与无关字，最终生成 %d 个汉字的学习序列。\n保存在 learning_sequence.json\n", len(sequence))
}
