import { Project, service } from "@/core/Project";
import { easeOutExpo } from "@/core/service/feedbackService/effectEngine/mathTools/easings";
import { Settings } from "@/core/service/Settings";
import { SoundService } from "../service/feedbackService/SoundService";
import { Entity } from "@/core/stage/stageObject/abstract/StageEntity";
import { Direction } from "@/types/directions";
import { Queue, Vector } from "@graphif/data-structures";
import { Rectangle } from "@graphif/shapes";
import { toast } from "sonner";

/**
 * 摄像机
 *
 * 该摄像机可以看成是悬浮在空中的，能上下左右四个方向喷气的小型飞机。
 * 喷气的含义是：按下WASD键可以控制四个喷气孔喷气，产生动力，松开立刻失去动力。
 * 同时空气有空气阻力，会对速度的反方向产生阻力。
 * 但滚轮会控制摄像机的缩放镜头。同时缩放大小也会影响喷气动力的大小，越是观看细节，喷的动力越小，移动越慢。
 */
@service("camera")
export class Camera {
  static validScale(value: number, fallback: number): number {
    return Number.isFinite(value) && value > 0 ? value : fallback;
  }
  /**
   * 空气摩擦力速度指数
   * 指数=2，表示 f = -k * v^2
   * 指数=1，表示 f = -k * v
   * 指数越大，速度衰减越快
   */
  readonly frictionExponent = 1.5;

  /**
   * 摄像机的位置（世界坐标）
   * 实际上代表的是 currentLocation
   */
  location: Vector = Vector.getZero();
  /**
   * 上次鼠标缩放滚轮交互位置
   * 世界坐标
   */

  targetLocationByScale: Vector = Vector.getZero();

  /** 当前的 画布/摄像机移动的速度矢量 */
  speed: Vector = Vector.getZero();

  /**
   * 可以看成一个九宫格，主要用于处理 w s a d 按键移动，
   * 当同时按下w和s，这个值会是(-1,-1)，表示朝着左上移动
   */

  accelerateCommander: Vector = Vector.getZero();

  /**
   * 当前镜头缩放比例 >1放大 <1缩小
   * 会逐渐趋近于目标缩放比例
   */
  currentScale: number = 1;
  /** 目标镜头缩放比例 */
  targetScale: number = 1;

  /**
   * 震动特效导致的位置偏移
   * 也就是当有震动特效的时候，不是舞台在震动，而是摄像机在震动
   */
  readonly shakeLocation: Vector = Vector.getZero();

  /**
   * 记录的摄像机位置和缩放大小
   */
  private savedCameraState: { location: Vector; scale: number } | null = null;

  // pageup / pagedown 爆炸式移动

  private readonly shockMoveDiffLocationsQueue = new Queue<Vector>();
  /**
   * 触发一次翻页式移动
   *
   * 触发一次后，接下来的60帧里，摄像机都会移动一小段距离，朝向目的位置移动
   */
  pageMove(direction: Direction) {
    // 计算爆炸式移动的目标位置
    const targetLocation = this.location.clone();
    const rect = this.project.renderer.getCoverWorldRectangle();
    if (direction === Direction.Up) {
      targetLocation.y -= rect.height * 0.5;
    } else if (direction === Direction.Down) {
      targetLocation.y += rect.height * 0.5;
    } else if (direction === Direction.Left) {
      targetLocation.x -= rect.width * 0.5;
    } else if (direction === Direction.Right) {
      targetLocation.x += rect.width * 0.5;
    }
    // 生成接下来一些帧里的移动轨迹位置点。
    this.bombMove(targetLocation);
  }
  /**
   * 爆炸式移动
   * @param targetLocation 摄像机即将要移动到的世界坐标
   */
  bombMove(targetLocation: Vector, frameCount = 40) {
    // 先清空之前的队列
    this.shockMoveDiffLocationsQueue.clear();
    // 生成接下来一些帧里的移动轨迹位置点。
    const movePoints = [];
    for (let i = 0; i < frameCount; i++) {
      // 进度：0~1
      const rate = easeOutExpo(i / frameCount);
      const newPoint = this.location.add(targetLocation.subtract(this.location).multiply(rate));
      movePoints.push(newPoint);
    }
    // 根据位置轨迹点生成距离变化小向量段
    const diffLocations = [];
    for (let i = 1; i < movePoints.length; i++) {
      const diff = movePoints[i].subtract(movePoints[i - 1]);
      diffLocations.push(diff);
      // 将距离变化加入队列
      this.shockMoveDiffLocationsQueue.enqueue(diff);
    }
  }

  private tickIndex = -1;
  private hasResetOnOpen = false;
  private lastScaleTick = 0;
  private scaleStep = 1;

  tick() {
    const now = performance.now();
    this.scaleStep = this.lastScaleTick ? Math.min(6, Math.max(0.1, (now - this.lastScaleTick) / (1000 / 60))) : 1;
    this.lastScaleTick = now;
    // --- 初次打开文件的时候，重制视野
    this.tickIndex++; // 从0开始
    if (this.tickIndex >= 3 && !this.hasResetOnOpen) {
      this.reset(); // 刚打开文件的时候，重制视野。如果画布还没挂载（w=0或h=0），会在后续tick中重试
    }

    // 计算摩擦力 与速度方向相反,固定值,但速度为0摩擦力就不存在
    // 获得速度的大小和方向

    if (Number.isNaN(this.location.x) || Number.isNaN(this.location.y)) {
      // 实测只有把摩擦力和动力都拉满时才会瞬间触发NaN，当玩家正常数据状态下有意识地向远处飞时反而不会触发
      // 因此这个彩蛋可能是个bug。先暂时改成正常的提示语
      // this.project.effects.addEffect(new TextRiseEffect("派蒙：前面的区域以后再来探索吧？"));
      toast.error("数值溢出了，已自动重置视野" + `${this.location.x}, ${this.location.y}`);
      this.speed = Vector.getZero();
      this.reset();
      return;
    }

    this.currentScale = Camera.validScale(this.currentScale, 1);
    this.targetScale = Camera.validScale(this.targetScale, this.currentScale);
    // 冲击式移动
    if (!this.shockMoveDiffLocationsQueue.isEmpty()) {
      const diffLocation = this.shockMoveDiffLocationsQueue.dequeue();
      if (diffLocation !== undefined) {
        this.location = this.location.add(diffLocation);
      }
    }

    if (!this.speed.isZero() || !this.accelerateCommander.isZero()) {
      this.tickInertialMove();
    }

    if (this.currentScale !== this.targetScale) {
      const followPointer =
        Settings.scaleCameraByMouseLocation && this.tickNumber > this.allowScaleFollowMouseLocationTicks;
      const pointer = followPointer ? this.project.renderer.transformWorld2View(this.targetLocationByScale) : undefined;
      const previousScale = this.currentScale;
      this.dealCameraScaleInTick();
      if (pointer && this.currentScale !== previousScale) {
        this.setLocationByOtherLocation(this.targetLocationByScale, pointer);
      }
    }
    if (this.isStartZoomIn) {
      this.targetScale *= 1.05;
    }
    if (this.isStartZoomOut) {
      this.targetScale *= 0.95;
    }
    this.targetScale = Camera.validScale(this.targetScale, this.currentScale);
    this.tickNumber++;
  }

  private tickInertialMove() {
    const friction = this.speed.isZero()
      ? Vector.getZero()
      : this.speed
          .normalize()
          .multiply(-1)
          .multiply(Settings.moveFriction * this.speed.magnitude() ** this.frictionExponent)
          .limitX(-300, 300)
          .limitY(-300, 300);
    // 缩小时提高世界坐标的移动速度，便于移动到较远的节点。
    const power = this.accelerateCommander
      .multiply(Settings.moveAmplitude * (1 / this.currentScale) ** 2)
      .limitX(-300, 300)
      .limitY(-300, 300);
    this.speed = this.speed.add(power).add(friction);
    this.location = this.location.add(this.speed);
  }
  /**
   * 当前的帧编号
   */
  private tickNumber = 0;
  /**
   * 多少帧以后，才能继续跟随鼠标缩放
   */
  private allowScaleFollowMouseLocationTicks = 0;
  setAllowScaleFollowMouseLocationTicks(ticks: number) {
    this.allowScaleFollowMouseLocationTicks = ticks;
  }

  zoomInByKeyboardPress() {
    this.targetScale *= 1 + Settings.cameraKeyboardScaleRate;
    this.addScaleFollowMouseLocationTime(5);
  }

  zoomOutByKeyboardPress() {
    this.targetScale *= 1 - Settings.cameraKeyboardScaleRate;
    this.addScaleFollowMouseLocationTime(5);
  }

  public addScaleFollowMouseLocationTime(sec: number) {
    this.allowScaleFollowMouseLocationTicks = this.tickNumber + sec * 60;
  }

  public isStartZoomIn: boolean = false;
  public isStartZoomOut: boolean = false;

  /**
   * 修改摄像机位置，但是通过一种奇特的方式来修改
   * 将某个世界坐标位置对准当前的某个视野坐标位置，来修改摄像机位置
   * @param otherWorldLocation
   * @param viewLocation
   */
  private setLocationByOtherLocation(otherWorldLocation: Vector, viewLocation: Vector) {
    const otherLocationView = this.project.renderer.transformWorld2View(otherWorldLocation);
    const leftTopLocationWorld = this.project.renderer.transformView2World(otherLocationView.subtract(viewLocation));
    const rect = this.project.renderer.getCoverWorldRectangle();
    this.location = leftTopLocationWorld.add(rect.size.divide(2));
  }

  /**
   * 强制清除移动动力命令
   * 防止无限滚屏
   */
  clearMoveCommander() {
    this.accelerateCommander = Vector.getZero();
  }

  /**
   * 突然停止摄像机所有运动
   * 清除移动动力、速度、缩放操作
   */
  stopImmediately() {
    this.targetScale = this.currentScale;
    this.accelerateCommander = Vector.getZero();
    this.speed = Vector.getZero();
    this.isStartZoomIn = false;
    this.isStartZoomOut = false;
    this.shockMoveDiffLocationsQueue.clear();
  }

  applyGesture(previous: Vector, current: Vector, scaleFactor: number) {
    if (!Number.isFinite(scaleFactor) || scaleFactor <= 0) return;
    const anchor = this.project.renderer.transformView2World(previous);
    this.stopImmediately();
    this.currentScale = Camera.validScale(this.currentScale * scaleFactor, this.currentScale);
    this.targetScale = this.currentScale;
    const center = new Vector(this.project.renderer.w / 2, this.project.renderer.h / 2);
    this.location = anchor.subtract(current.subtract(center).subtract(this.shakeLocation).divide(this.currentScale));
    this.targetLocationByScale = anchor;
  }

  panByViewDelta(delta: Vector) {
    this.stopImmediately();
    this.location = this.location.add(delta.divide(this.currentScale));
  }

  /**
   * 单纯缩放镜头
   * 让currentScale不断逼近targetScale
   * @returns 缩放前后变化的比值
   */
  private dealCameraScaleInTick() {
    // 直接手势已经设置了精确缩放值，不能再由逐帧舍入改变它。
    if (this.currentScale === this.targetScale) return 1;
    let newCurrentScale = this.currentScale;
    const rate = 1 - Math.pow(1 - Settings.scaleExponent, this.scaleStep);

    if (this.currentScale < this.targetScale) {
      newCurrentScale = Math.min(this.currentScale + (this.targetScale - this.currentScale) * rate, this.targetScale);
    } else if (this.currentScale > this.targetScale) {
      newCurrentScale = Math.max(this.currentScale - (this.currentScale - this.targetScale) * rate, this.targetScale);
    }
    if (
      Math.abs(newCurrentScale / this.targetScale - 1) *
        Math.max(this.project.renderer.w || 1, this.project.renderer.h || 1) <
      0.1
    ) {
      newCurrentScale = this.targetScale;
    }
    const diff = newCurrentScale / this.currentScale;
    this.currentScale = newCurrentScale;

    return diff;
  }

  // 确保这个函数在软件打开的那一次调用
  constructor(private readonly project: Project) {}

  /**
   * 重置摄像机的缩放，让其画面刚好能容下舞台上所有内容的外接矩形
   * 还是不要有动画过度了，因为过度效果会带来一点卡顿（2024年10月25日）
   */
  reset() {
    // --防止初次打开文件就重制视野，导致NaN--
    if (this.project.renderer.w === 0 || this.project.renderer.h === 0) {
      return;
    }
    this.hasResetOnOpen = true;
    // --
    this.location = this.project.stageManager.getCenter();
    this.targetLocationByScale = this.location.clone();
    // this.currentScale = 0.01;
    const allEntitiesSize = this.project.stageManager.getSize();
    allEntitiesSize.multiply(Settings.cameraResetViewPaddingRate);
    // 添加缩放上限，与resetByRectangle方法保持一致
    this.currentScale = Math.min(
      Settings.cameraResetViewPaddingRate,
      Math.min(this.project.renderer.h / allEntitiesSize.y, this.project.renderer.w / allEntitiesSize.x),
    );
    this.targetScale = this.currentScale;
    this.stopImmediately();
    SoundService.play.viewAdjustSoundFile();
  }

  resetBySelected() {
    const selectedEntity: Entity[] = this.project.stageManager.getSelectedEntities();
    if (selectedEntity.length === 0) {
      this.reset();
      return;
    }
    const viewRectangle = Rectangle.getBoundingRectangle(selectedEntity.map((e) => e.collisionBox.getRectangle()));
    this.resetByRectangle(viewRectangle);
    SoundService.play.viewAdjustSoundFile();
  }

  resetByRectangle(viewRectangle: Rectangle) {
    const center = viewRectangle.center;
    this.location = center;
    this.targetLocationByScale = center.clone();

    const selectedRectangleSize = viewRectangle.size.multiply(Settings.cameraResetViewPaddingRate);

    // 再取max是为了防止缩放过大
    this.currentScale = Math.min(
      Settings.cameraResetMaxScale,
      Math.min(this.project.renderer.h / selectedRectangleSize.y, this.project.renderer.w / selectedRectangleSize.x),
    );
    this.targetScale = this.currentScale;
  }

  resetScale() {
    this.currentScale = 1;
    this.targetScale = 1;
  }

  resetLocationToZero() {
    this.bombMove(Vector.getZero());
  }

  /**
   * 保存当前摄像机状态
   * 只有在当前没有保存状态的情况下才保存
   */
  saveCameraState() {
    // 只有在当前没有保存状态的情况下才保存
    if (!this.savedCameraState) {
      this.savedCameraState = {
        location: this.location.clone(),
        scale: this.currentScale,
      };
    }
  }

  /**
   * 恢复之前保存的摄像机状态
   * 恢复后清除保存的状态，以便下次使用
   */
  restoreCameraState() {
    if (this.savedCameraState) {
      this.location = this.savedCameraState.location.clone();
      this.targetLocationByScale = this.savedCameraState.location.clone();
      this.currentScale = this.savedCameraState.scale;
      this.targetScale = this.savedCameraState.scale;
      // 恢复后清除保存的状态，以便下次使用
      this.savedCameraState = null;
    }
  }

  isDefaultZoom(): boolean {
    return 0.1 < this.currentScale && this.currentScale < 4;
  }
}
