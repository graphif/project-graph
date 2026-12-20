package presentation

import "regexp"

// The on-canvas label is a view of the name. Editing and storage keep the
// original token, including for names contributed by other versions.
var logicName = regexp.MustCompile(`^#[a-zA-Z0-9_]+#$`)

var logicLabels = map[string]string{
	"ADD": "+", "SUB": "-", "MUL": "×", "DIV": "÷", "MOD": "%", "POW": "幂",
	"FLOOR": "⌊ ⌋", "CEIL": "⌈ ⌉", "ROUND": "round", "SQRT": "√", "ABS": "| |",
	"AND": "and", "NOT": "not", "OR": "or", "XOR": "xor", "TEST": "测试",
	"LT": "<", "LTE": "≤", "GT": ">", "GTE": "≥", "EQ": "==", "NEQ": "≠",
	"MAX": "Max", "MIN": "Min", "SIN": "sin", "TAN": "tan", "COS": "cos",
	"ATAN": "arctan", "ASIN": "arcsin", "ACOS": "arccos", "LOG": "log", "LN": "ln", "EXP": "exp",
	"LEN": "字符长度", "SPLIT": "分割", "CONNECT": "连接", "COPY": "复制", "REPLACE": "替换",
	"UPPER": "大写", "LOWER": "小写", "CHECK_REGEX_MATCH": "正则匹配", "COUNT": "count",
	"AVE": "平均值", "MODE": "众数", "MEDIAN": "中位数", "VARIANCE": "方差", "STANDARD_DEVIATION": "标准差",
	"SET_VAR": "设置变量", "GET_VAR": "获取变量", "RANDOM": "Random", "RANDOM_INT": "随机整数",
	"RANDOM_FLOAT": "随机浮点数", "RANDOM_ITEM": "随机选项", "RANDOM_ITEMS": "随机选项组", "RANDOM_POISSON": "泊松分布随机数",
	"RGB": "通过RGB设置节点颜色", "RGBA": "通过RGBA设置节点颜色", "GET_NODE_RGBA": "获取节点颜色",
	"GET_NODE_UUID": "获取节点UUID", "GET_SIZE": "获取节点大小", "IS_COLLISION": "碰撞检测",
	"GET_LOCATION": "获取节点位置", "SET_LOCATION": "设置节点位置", "GET_LOCATION_BY_UUID": "根据UUID获得节点位置",
	"SET_LOCATION_BY_UUID": "根据UUID设置节点位置", "GET_MOUSE_LOCATION": "获取鼠标窗口位置",
	"GET_MOUSE_WORLD_LOCATION": "获取鼠标世界位置", "GET_CAMERA_LOCATION": "获取相机位置", "SET_CAMERA_LOCATION": "设置相机位置",
	"SET_CAMERA_SCALE": "设置相机缩放", "GET_CAMERA_SCALE": "获取相机缩放", "FPS": "FPS",
	"GET_TIME": "获取当前时间戳", "GET_DATE_TIME": "获取当前日期时间", "ADD_DATE_TIME": "增加当前日期时间",
	"DELAY_COPY": "延迟复制", "PLAY_SOUND": "播放声音", "SEARCH_CONTENT": "搜索内容", "REPLACE_GLOBAL_CONTENT": "全局替换内容",
	"COLLECT_NODE_NAME_BY_RGBA": "根据颜色收集节点名称", "COLLECT_NODE_DETAILS_BY_RGBA": "根据颜色收集节点详情",
	"DELETE_PEN_STROKE_BY_COLOR": "删除画笔颜色的笔画", "IS_HAVE_ENTITY_ON_LOCATION": "判断某位置是否存在实体",
	"CREATE_TEXT_NODE_ON_LOCATION": "在指定位置创建节点",
}
