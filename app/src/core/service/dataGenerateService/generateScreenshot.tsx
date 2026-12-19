import { loadAllServicesBeforeInit } from "@/core/loadAllServices";
import { Project } from "@/core/Project";
import { PathString } from "@/utils/pathString";
import { RecentFileManager } from "../dataFileService/RecentFileManager";
import { ReferenceFileScanner } from "../dataFileService/ReferenceFileScanner";
import { Section } from "@/core/stage/stageObject/entity/Section";
import { URI } from "vscode-uri";
import { Rectangle } from "@graphif/shapes";
import { Vector } from "@graphif/data-structures";
import { prepareLatexExport } from "./stageExportEngine/prepareLatexExport";

/**
 * 从一个文件中生成截图
 */
export namespace GenerateScreenshot {
  /**
   * 创建临时Canvas并渲染Project
   * @param project 项目实例
   * @param targetRect 目标矩形区域
   * @param maxDimension 自定义最大边长度，默认为1920
   * @returns 截图的Blob对象
   */
  async function renderProjectToBlob(
    project: Project,
    targetRect: Rectangle,
    maxDimension: number = 1920,
  ): Promise<Blob> {
    const visible = project.stageManager
      .getEntities()
      .filter((entity) => !project.renderer.isOverView(targetRect, entity));
    const latex = await prepareLatexExport(project, visible);
    // 计算缩放比例，确保最终截图宽高不超过maxDimension
    let scaleFactor = 1;
    if (targetRect.width > maxDimension || targetRect.height > maxDimension) {
      const widthRatio = maxDimension / targetRect.width;
      const heightRatio = maxDimension / targetRect.height;
      scaleFactor = Math.min(widthRatio, heightRatio);
    }
    const canvasWidth = Math.min(targetRect.width * scaleFactor + 2, maxDimension + 2);
    const canvasHeight = Math.min(targetRect.height * scaleFactor + 2, maxDimension + 2);
    const screenshot = project.renderer.captureCanvas(canvasWidth, canvasHeight, targetRect.center, scaleFactor, latex);
    return new Promise<Blob>((resolve, reject) => {
      screenshot.toBlob((blob) => {
        if (blob) resolve(blob);
        else reject(new Error("PNG encoding failed"));
      }, "image/png");
    });
  }

  /**
   * 根据文件名查找对应的 URI
   *
   * 查找优先级：
   * 1. 若提供了 currentProjectPath，优先在当前项目的引用文件夹中查找
   * 2. 兜底：从最近打开文件列表中查找
   *
   * @returns 找到时返回 URI，否则返回 undefined
   */
  async function resolveFileUri(fileName: string, currentProjectPath?: string): Promise<URI | undefined> {
    if (currentProjectPath) {
      const foundPath = await ReferenceFileScanner.findFileInReferenceFolder(currentProjectPath, fileName);
      if (foundPath) return URI.file(foundPath);
    }
    const recentFiles = await RecentFileManager.getRecentFiles();
    const file = recentFiles.find((f) => PathString.getFileNameFromPath(f.uri.fsPath) === fileName);
    return file?.uri;
  }

  /**
   * 根据文件名和分组框名生成截图
   *
   * @param fileName 文件名
   * @param sectionName 分组框名
   * @param maxDimension 自定义最大边长度，默认为1920
   * @param currentProjectPath 当前项目路径（用于在引用文件夹中优先查找）
   * @returns 截图的Blob对象
   */
  export async function generateSection(
    fileName: string,
    sectionName: string,
    maxDimension: number = 1920,
    currentProjectPath?: string,
  ): Promise<Blob | undefined> {
    try {
      const fileUri = await resolveFileUri(fileName, currentProjectPath);
      if (!fileUri) return undefined;

      const project = new Project(fileUri);
      loadAllServicesBeforeInit(project);
      await project.init();

      // 查找指定名称的Section
      const targetSection = project.stage.find((obj) => obj instanceof Section && obj.text === sectionName);
      if (!targetSection) {
        console.error(`分组框 【${sectionName}】 没有发现 in file ${fileName}`);
        return undefined;
      }

      // 调整相机位置到Section
      const sectionRect = targetSection.collisionBox.getRectangle();
      project.camera.location = sectionRect.center;

      // 渲染并获取截图
      const blob = await renderProjectToBlob(project, sectionRect, maxDimension);

      project.dispose();
      return blob;
    } catch (error) {
      console.error("根据Section生成截图失败", error);
      return undefined;
    }
  }

  /**
   * 生成整个文件内容的广视野截图
   *
   * @param fileName 文件名
   * @param maxDimension 自定义最大边长度，默认为1920
   * @param currentProjectPath 当前项目路径（用于在引用文件夹中优先查找）
   * @returns 截图的Blob对象
   */
  export async function generateFullView(
    fileName: string,
    maxDimension: number = 1920,
    currentProjectPath?: string,
  ): Promise<Blob | undefined> {
    try {
      const fileUri = await resolveFileUri(fileName, currentProjectPath);
      if (!fileUri) return undefined;

      const project = new Project(fileUri);
      loadAllServicesBeforeInit(project);
      await project.init();

      // 使用相机的reset方法重置视野，以适应所有内容
      project.camera.reset();

      // 获取整个舞台的边界矩形
      const stageSize = project.stageManager.getSize();
      const stageCenter = project.stageManager.getCenter();
      const fullRect = new Rectangle(stageCenter.subtract(stageSize.divide(2)), stageSize);

      // 渲染并获取截图
      const blob = await renderProjectToBlob(project, fullRect, maxDimension);

      project.dispose();
      return blob;
    } catch (error) {
      console.error("生成广视野截图失败", error);
      return undefined;
    }
  }

  /**
   * 从当前活动项目生成截图
   * @param project 当前活动项目
   * @param targetRect 目标矩形区域
   * @param maxDimension 自定义最大边长度，默认为1920
   * @returns 截图的Blob对象
   */
  export async function generateFromActiveProject(
    project: Project,
    targetRect: Rectangle,
    maxDimension: number = 1920,
  ): Promise<Blob | undefined> {
    const margin = 40;
    const expandedRect = new Rectangle(
      targetRect.location.subtract(new Vector(margin, margin)),
      targetRect.size.add(new Vector(margin * 2, margin * 2)),
    );
    return renderProjectToBlob(project, expandedRect, maxDimension);
  }
}
